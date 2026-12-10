package factories

import (
	"strings"

	"go.laravel.com/factory"

	"app/models"
)

var Project = factory.New(func(fake *factory.Faker) models.Project {
	name := fake.Unique().Word() + "-" + fake.Word()
	slug := strings.ToLower(strings.ReplaceAll(name, " ", "-"))

	return models.Project{
		Slug: slug,
		Name: name,
	}
})
