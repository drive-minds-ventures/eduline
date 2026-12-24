// Package deps is the bag of shared services handed to every module. Modules never construct these.
package deps

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/drive-minds-ventures/eduline/backend/internal/bitrix"
	"github.com/drive-minds-ventures/eduline/backend/internal/config"
	"github.com/drive-minds-ventures/eduline/backend/internal/contractdoc"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/jobs"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/mail"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/push"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

type Deps struct {
	Config config.Config
	DB     *pgxpool.Pool
	Bitrix *bitrix.Client
	// BitrixOAuth: staff sign-in with Bitrix24 and changes made as that person. nil = not set up.
	BitrixOAuth *bitrix.OAuth
	Jobs        *jobs.Queue
	Storage     storage.Store
	Push        push.Sender
	Mail        mail.Sender
	// ToPDF turns a Word document into a PDF with the same layout. nil = not set up (TOPDF_URL): contracts are set simply.
	ToPDF contractdoc.Convert
}
