package factories

import (
	"time"

	"go.laravel.com/factory"

	"app/models"
)

var User = factory.New(func(fake *factory.Faker) models.User {
	return models.User{
		Name:            fake.Name(),
		Email:           fake.Unique().Email(),
		EmailVerifiedAt: new(fake.Now()),
		SystemRole:      models.RoleMember,
		Status:          models.StatusActive,
	}
})

func Unverified(_ *factory.Faker, user *models.User) {
	user.EmailVerifiedAt = nil
}

func Admin(_ *factory.Faker, user *models.User) {
	user.SystemRole = models.RoleAdmin
}

func Pending(_ *factory.Faker, user *models.User) {
	user.Status = models.StatusPending
}

func Suspended(_ *factory.Faker, user *models.User) {
	user.Status = models.StatusSuspended
	user.SuspendedAt = new(time.Now().UTC())
}
