package episode

import (
	"context"

	"github.com/gofiber/fiber/v3"
	"github.com/waasi/fibril/pkgs/conventions"
	"github.com/waasi/fibril/pkgs/data/forms"
	"github.com/waasi/fibril/pkgs/storage/files"

	"media/pkgs/models/episodes"
	"media/types"
	views "media/views/episode"
)

func createEpisode(deps types.Deps) fiber.Handler {
	recordFiles := files.New[episodes.Episode](deps.Storage)
	return func(ctx fiber.Ctx) error {
		return forms.Submit(ctx.Context(), forms.Submission[episodes.Episode]{
			ContentType: ctx.Get(fiber.HeaderContentType),
			Body:        ctx.Body(),
			Save: func(ctx context.Context, document episodes.Episode) (episodes.Episode, error) {
				return recordFiles.Create(ctx, deps.Models.Episodes(), document)
			},
			Invalid: renderInvalid(ctx, deps),
			Saved: func(created episodes.Episode) error {
				shown, err := recordFiles.Show(ctx.Context(), created)
				if err != nil {
					return err
				}
				return conventions.Render(ctx.Status(fiber.StatusCreated),
					conventions.Redirect("/episodes/"+created.ID.String(), "Episode created."),
					conventions.JSON(views.ShowJSON(views.ShowData{Document: shown})),
				)
			},
		})
	}
}
