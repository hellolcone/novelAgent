package repo

import (
	"context"
	"errors"
	"time"

	"gorm.io/gorm"

	"novelagent/common/dberr"
	"novelagent/user/internal/model"
	"novelagent/user/internal/query"
)

// UserRepo 封装 user_svc.users 表的查询与写入。
type UserRepo struct {
	q *query.Query
}

func (r *UserRepo) do(ctx context.Context) query.IUserDo {
	return r.q.User.WithContext(ctx)
}

// FindByID 按主键查询用户；不存在时返回 dberr.ErrNotFound。
func (r *UserRepo) FindByID(ctx context.Context, id int64) (*model.User, error) {
	u := r.q.User
	user, err := r.do(ctx).Where(u.ID.Eq(id)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return user, err
}

// FindByEmail 按邮箱查询用户；不存在时返回 dberr.ErrNotFound。
func (r *UserRepo) FindByEmail(ctx context.Context, email string) (*model.User, error) {
	u := r.q.User
	user, err := r.do(ctx).Where(u.Email.Eq(email)).First()
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, dberr.ErrNotFound
	}
	return user, err
}

// Create 创建新用户；邮箱唯一索引冲突时返回 dberr.ErrDuplicate。
func (r *UserRepo) Create(ctx context.Context, user *model.User) error {
	err := r.do(ctx).Create(user)
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return dberr.ErrDuplicate
	}
	return err
}

// UpdateLastLogin 登录成功后原子校验账号仍处于正常态（status = 1），记录最后安全登录 IP 与时间并清空临时封禁截止时间。
// 返回 updated=false 表示账号在验密期间已被永久封禁或删除，调用方不得签发新会话。
func (r *UserRepo) UpdateLastLogin(ctx context.Context, userID int64, ip string, loginAt time.Time) (bool, error) {
	u := r.q.User
	info, err := r.do(ctx).
		Where(u.ID.Eq(userID), u.Status.Eq(1)).
		Updates(map[string]any{
			"last_login_ip": ip,
			"last_login_at": loginAt,
			"locked_until":  nil,
			"updated_at":    loginAt,
		})
	if err != nil {
		return false, err
	}
	return info.RowsAffected > 0, nil
}

// LockUntil 写入临时封禁截止时间（1 天或 7 天），保持 status=1（到期自然失效，无需定时任务）。
func (r *UserRepo) LockUntil(ctx context.Context, userID int64, until time.Time) error {
	u := r.q.User
	_, err := r.do(ctx).
		Where(u.ID.Eq(userID)).
		Updates(map[string]any{
			"locked_until": until,
			"updated_at":   time.Now(),
		})
	return err
}

// Ban 永久封禁指定账号：将 status 置为 0，并记录封禁截止时间（通常为 100 年后）。
func (r *UserRepo) Ban(ctx context.Context, userID int64, until time.Time) error {
	u := r.q.User
	_, err := r.do(ctx).
		Where(u.ID.Eq(userID)).
		Updates(map[string]any{
			"status":       0,
			"locked_until": until,
			"updated_at":   time.Now(),
		})
	return err
}
