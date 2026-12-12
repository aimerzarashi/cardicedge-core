package command

import (
	"context"
	"errors"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// 紐づけで先を越されたときに、① から読み直す回数の上限。同じアカウントの紐づけに先を越されたのなら、読み直せば ① で見えて終わる。
// 前のアカウントで紐づけ済みのメールアドレスは、読み直しても同じなので、上限に当たってからオペレーターではないとする
const maxLinkAttempts = 3

type OperatorHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[operator.ID]
	now        func() time.Time
}

func NewOperatorHandler(store domain.EventStore, identifier domain.Identifier[operator.ID], now func() time.Time) *OperatorHandler {
	return &OperatorHandler{store: store, identifier: identifier, now: now}
}

// 入力の誤りは input.Errors、登録済みのメールアドレスなら ErrOperatorEmailAlreadyRegistered
func (c *OperatorHandler) Register(ctx context.Context, emailValue string) error {
	email, err := newEmail(emailValue)
	if err != nil {
		return err
	}
	if err := c.register(ctx, email); err != nil {
		if errors.Is(err, operator.ErrOperatorEmailAlreadyRegistered) {
			return ErrOperatorEmailAlreadyRegistered
		}
		return err
	}
	return nil
}

// 起動時に呼ぶ。オペレーターを一度も登録していないときだけ登録し、登録したかを返す（2 回目以降の起動で、環境変数を変えても増やさない）。
// 判断は OperatorLifecycleTag の種類だけで読む。値を決めずに読むのは、この起動時の 1 回だけ（README の「境界の決め方」）
func (c *OperatorHandler) RegisterInitial(ctx context.Context, emailValue string) (bool, error) {
	email, err := newEmail(emailValue)
	if err != nil {
		return false, err
	}
	registered, err := c.store.HasTagType(ctx, operator.OperatorLifecycleTagType())
	if err != nil || registered {
		return false, err
	}
	if err := c.register(ctx, email); err != nil {
		// 同じ設定の複数台が同時に起動して先を越された。同じアドレスのタグを取り合うので、後の台は衝突するか、名簿に載ったアドレスを見る
		if errors.Is(err, operator.ErrOperatorEmailAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (c *OperatorHandler) register(ctx context.Context, email operator.Email) error {
	// 取引の外で読む。読んだ後の書き込みは Save が版の行の一意の制約で見つけるので、取引の中で読んでも守りは変わらず、
	// 外で読めば、同じタグに書くほかの取引を待たせる時間が、版の行を入れてから確定するまでだけになる
	loaded, err := c.store.Load(ctx, operator.OperatorEmailTag(email))
	if err != nil {
		return err
	}
	emailState, err := operator.EvolveOperatorEmail(email, loaded)
	if err != nil {
		return err
	}
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	if _, err := rdb.Transact(ctx, func(ctx context.Context) (struct{}, error) {
		operatorID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return struct{}{}, err
		}
		now := c.now()
		// 新しいオペレーターは Load せず、初期状態から判定する（発行したばかりの ID のタグには、まだ誰も書いていない）
		operatorState := operator.OperatorInitialState(operatorID)
		registered, err := operator.DecideOperatorRegister(
			operatorState,
			operator.OperatorRegisterCommand{PublicID: publicID},
			now,
		)
		if err != nil {
			return struct{}{}, err
		}
		emailRegistered, err := operator.DecideOperatorEmailRegister(
			emailState,
			operator.OperatorEmailRegisterCommand{OperatorID: operatorID, Email: email},
			now,
		)
		if err != nil {
			return struct{}{}, err
		}
		versions, err := domain.MergeVersions(operatorState, emailState)
		if err != nil {
			return struct{}{}, err
		}
		if _, err := c.store.Save(ctx, versions, append(registered, emailRegistered...)); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, nil
	}); err != nil {
		return err
	}
	return nil
}

// 認証ミドルウェアが、検証済みの JWT の値で呼ぶ。(iss, sub) に紐づいたオペレーターを context に載せて返す。
// まだ紐づいていなければ、確認済みのメールアドレス（emailVerified が true のときの emailValue）で名簿に載ったオペレーターを引いて紐づける。
// どちらでもなければ、オペレーターを載せずに返す（入口では拒否せず、操作ごとの認可で断る）。
// iss・sub の形が正しくなければ ErrInvalidCredentials
func (c *OperatorHandler) Authenticate(ctx context.Context, issuerValue, subjectValue, emailValue string, emailVerified bool) (context.Context, error) {
	issuer, err := operator.NewIssuer(issuerValue)
	if err != nil {
		return ctx, ErrInvalidCredentials
	}
	subject, err := operator.NewSubject(subjectValue)
	if err != nil {
		return ctx, ErrInvalidCredentials
	}
	account := operator.Account{Issuer: issuer, Subject: subject}
	// 確認していないメールアドレスでは紐づけない（他人のメールアドレスでサインアップしても、オペレーターになれないように）
	email, err := operator.NewEmail(emailValue)
	verified := emailVerified && err == nil
	for attempt := 1; ; attempt++ {
		// ① (iss, sub) の名簿: 紐づけ済みなら、そのオペレーター。ほとんどの呼び出しはここで終わる
		accountLoaded, err := c.store.Load(ctx, operator.OperatorAccountTag(account))
		if err != nil {
			return ctx, err
		}
		accountState, err := operator.EvolveOperatorAccount(account, accountLoaded)
		if err != nil {
			return ctx, err
		}
		if operatorID, linked := accountState.LinkedOperator(account); linked {
			return authentication.WithOperator(ctx, operatorID), nil
		}
		if !verified {
			return ctx, nil
		}
		// ② メールアドレスの名簿を読み、(iss, sub) の名簿に紐づける
		emailLoaded, err := c.store.Load(ctx, operator.OperatorEmailTag(email))
		if err != nil {
			return ctx, err
		}
		emailState, err := operator.EvolveOperatorEmail(email, emailLoaded)
		if err != nil {
			return ctx, err
		}
		events, err := operator.DecideOperatorAccountLink(
			accountState,
			operator.OperatorAccountLinkCommand{Account: account, Email: email, EmailState: emailState},
			c.now(),
		)
		if errors.Is(err, operator.ErrOperatorEmailNotRegistered) {
			return ctx, nil
		}
		// 紐づけ済みのアドレスは、① の後に同じアカウントの紐づけに先を越されたか（読み直せば ① で見える）、
		// 前のアカウントで紐づけ済み（DB の作り直し・iss の変更の後。読み直しても同じで、オペレーターではない）
		if errors.Is(err, operator.ErrOperatorEmailAlreadyLinked) {
			if attempt < maxLinkAttempts {
				continue
			}
			return ctx, nil
		}
		if err != nil {
			return ctx, err
		}
		versions, err := domain.MergeVersions(accountState, emailState)
		if err != nil {
			return ctx, err
		}
		if _, err := c.store.Save(ctx, versions, events); err != nil {
			// 同じアカウント・同じアドレスの紐づけが同時に来て先を越された。読み直せば ① で見える
			if errors.Is(err, domain.ErrConflict) && attempt < maxLinkAttempts {
				continue
			}
			return ctx, err
		}
		return authentication.WithOperator(ctx, emailState.Users[email]), nil
	}
}

func newEmail(value string) (operator.Email, error) {
	email, err := operator.NewEmail(value)
	if err != nil {
		return "", input.Errors{&input.InvalidFormat{Field: "email"}}
	}
	return email, nil
}
