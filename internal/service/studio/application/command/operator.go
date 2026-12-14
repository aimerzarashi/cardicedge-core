package command

import (
	"context"
	"errors"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type OperatorHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[operator.ID]
	now        func() time.Time
}

func NewOperatorHandler(
	store domain.EventStore, identifier domain.Identifier[operator.ID], now func() time.Time,
) *OperatorHandler {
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
		// 同じ設定の複数台が同時に起動して先を越された。同じアドレスのタグを取り合い、後の台は読み直して名簿に載ったアドレスを見る
		if errors.Is(err, operator.ErrOperatorEmailAlreadyRegistered) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// 衝突のやり直しを取引の外で囲む。取引の中でやり直すと、一意の制約の違反で中断した取引を使い続けることになるため。
// やり直すたびに ID を発行し直し、衝突した取引の ID は取り消しで残らない
func (c *OperatorHandler) register(ctx context.Context, email operator.Email) error {
	_, err := boundary.RetryOnConflict(ctx, func() ([]domain.RecordedEvent, error) {
		return rdb.Transact(ctx, func(ctx context.Context) ([]domain.RecordedEvent, error) {
			operatorID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return nil, err
			}
			return boundary.ExecuteOnce(ctx, c.store, operator.OperatorRegisterBoundary(operatorID, email),
				func(state operator.OperatorRegisterState) ([]domain.Event, error) {
					return operator.DecideOperatorRegister(
						state,
						operator.OperatorRegisterCommand{OperatorID: operatorID, PublicID: publicID, Email: email},
						c.now(),
					)
				})
		})
	})
	return err
}

// 認証ミドルウェアが、検証済みの JWT の値で呼ぶ。(iss, sub) に紐づいたオペレーターを context に載せて返す。
// まだ紐づいていなければ、確認済みのメールアドレス（emailVerified が true のときの emailValue）で名簿に載ったオペレーターを引いて紐づける。
// どちらでもなければ、オペレーターを載せずに返す（入口では拒否せず、操作ごとの認可で断る）。
// iss・sub の形が正しくなければ ErrInvalidCredentials
func (c *OperatorHandler) Authenticate(
	ctx context.Context, issuerValue, subjectValue, emailValue string, emailVerified bool,
) (context.Context, error) {
	issuer, err := operator.NewIssuer(issuerValue)
	if err != nil {
		return ctx, ErrInvalidCredentials
	}
	subject, err := operator.NewSubject(subjectValue)
	if err != nil {
		return ctx, ErrInvalidCredentials
	}
	account := operator.Account{Issuer: issuer, Subject: subject}
	// ① アカウントのタグだけを読む。ほとんどの呼び出しは紐づけ済みでここで終わるので、紐づけの境界（アドレスのタグも読む）を通さない
	accountLoaded, err := c.store.Load(ctx, operator.OperatorAccountTag(account))
	if err != nil {
		return ctx, err
	}
	accountState, err := operator.EvolveOperatorAccount(account, accountLoaded)
	if err != nil {
		return ctx, err
	}
	if accountState.Linked {
		return authentication.WithOperator(ctx, accountState.Operator), nil
	}
	// 確認していないメールアドレスでは紐づけない（他人のメールアドレスでサインアップしても、オペレーターになれないように）
	email, err := operator.NewEmail(emailValue)
	if !emailVerified || err != nil {
		return ctx, nil
	}
	// ② 紐づけの境界。① の後に同じアカウントの紐づけに先を越されても、境界がアカウントのタグも読むので、読み直せば紐づけ済みが見える
	// 紐づいたオペレーター。nil ならオペレーターではない（decide は読み直すたびに呼ばれるので、毎回入れ直す）
	var linked *operator.ID
	if err := boundary.Execute(ctx, c.store, operator.OperatorAccountLinkBoundary(account, email),
		func(state operator.OperatorAccountLinkState) ([]domain.Event, error) {
			linked = nil
			if state.Account.Linked {
				linked = &state.Account.Operator
				return nil, nil
			}
			events, err := operator.DecideOperatorAccountLink(
				state, operator.OperatorAccountLinkCommand{Account: account, Email: email}, c.now(),
			)
			// 名簿に無いアドレスと、前のアカウントで紐づけ済みのアドレス（DB の作り直し・iss の変更の後）は、オペレーターではない
			if errors.Is(err, operator.ErrOperatorEmailNotRegistered) ||
				errors.Is(err, operator.ErrOperatorEmailAlreadyLinked) {
				return nil, nil
			}
			if err != nil {
				return nil, err
			}
			linked = &state.EmailUser
			return events, nil
		}); err != nil {
		return ctx, err
	}
	if linked == nil {
		return ctx, nil
	}
	return authentication.WithOperator(ctx, *linked), nil
}

func newEmail(value string) (operator.Email, error) {
	email, err := operator.NewEmail(value)
	if err != nil {
		return "", input.Errors{&input.InvalidFormat{Field: "email"}}
	}
	return email, nil
}
