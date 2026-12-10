package factories

import (
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/models"
)

// Project makes an empty project.
var Project = factory.New(func(fake *factory.Faker) models.Project {
	return models.Project{
		Slug:        fake.Unique().Slug(),
		Name:        fake.Sentence(),
		AccentColor: "#2563eb",
	}
})

// Document makes an active markdown spec that cites one source. Pass ProjectID and the author ids.
var Document = factory.New(func(fake *factory.Faker) models.Document {
	return models.Document{
		Slug:     fake.Unique().Slug(),
		Title:    fake.Sentence(),
		Summary:  fake.Sentence(),
		Category: "spec",
		Status:   models.DocumentActive,
		Format:   models.FormatMarkdown,
		Tags:     db.NewJSON([]string{}),
		Evidence: db.NewJSON([]string{"file:README.md"}),
		Body:     fake.Sentence(),
	}
})

// Simulation makes a markdown proposal that expires in a day.
var Simulation = factory.New(func(fake *factory.Faker) models.Simulation {
	return models.Simulation{
		Slug:      fake.Unique().Slug(),
		Title:     fake.Sentence(),
		Summary:   fake.Sentence(),
		Format:    models.FormatMarkdown,
		Body:      fake.Sentence(),
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
	}
})

// DocumentComment makes a comment on a whole document.
var DocumentComment = factory.New(func(fake *factory.Faker) models.DocumentComment {
	return models.DocumentComment{Body: fake.Sentence()}
})
