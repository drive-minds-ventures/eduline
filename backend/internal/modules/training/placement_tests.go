package training

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/drive-minds-ventures/eduline/backend/internal/platform/audit"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/auth"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/db"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/httpx"
	"github.com/drive-minds-ventures/eduline/backend/internal/platform/storage"
)

const (
	placementTestSlug           = "default"
	maxPlacementImageSize       = 5 << 20  // 5 MiB
	maxPlacementAudioSize       = 10 << 20 // 10 MiB
	maxPlacementQuestions       = 100
	maxPlacementOptions         = 6
	maxExpiredPlacementAttempts = 2
	placementGracePeriod        = 30 * time.Second
	adminMediaURLTTL            = 2 * time.Hour
	minStudentMediaURLTTL       = 2 * time.Hour
)

var (
	placementImageExts  = []string{".jpg", ".jpeg", ".png", ".webp"}
	placementAudioExts  = []string{".mp3", ".m4a", ".wav"}
	placementMediaKeyRE = regexp.MustCompile(`^training-tests/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.(?:jpg|jpeg|png|webp|mp3|m4a|wav)$`)
)

/* ───────────── DTOs ───────────── */

type PlacementTestOption struct {
	ID        string  `json:"id"`
	Text      string  `json:"text"`
	ImageKey  *string `json:"imageKey,omitempty"`
	ImageURL  *string `json:"imageUrl,omitempty"`
	IsCorrect bool    `json:"isCorrect"`
}

type PlacementTestQuestion struct {
	ID             string                `json:"id"`
	Prompt         string                `json:"prompt"`
	Passage        string                `json:"passage,omitempty"`
	Points         int                   `json:"points"`
	TargetCourseID *string               `json:"targetCourseId,omitempty"`
	ImageKey       *string               `json:"imageKey,omitempty"`
	ImageURL       *string               `json:"imageUrl,omitempty"`
	ImageAlt       string                `json:"imageAlt,omitempty"`
	AudioKey       *string               `json:"audioKey,omitempty"`
	AudioURL       *string               `json:"audioUrl,omitempty"`
	MaxAudioPlays  *int                  `json:"maxAudioPlays,omitempty"`
	Options        []PlacementTestOption `json:"options"`
}

type PlacementTestBand struct {
	MinScore int    `json:"minScore"`
	MaxScore int    `json:"maxScore"`
	CourseID string `json:"courseId"`
}

type PlacementTestDraft struct {
	Title            string                  `json:"title"`
	Description      string                  `json:"description"`
	TimeLimitMinutes *int                    `json:"timeLimitMinutes"`
	ScoringMode      string                  `json:"scoringMode"`
	Questions        []PlacementTestQuestion `json:"questions"`
	Bands            []PlacementTestBand     `json:"bands"`
}

type PlacementTestVersionInfo struct {
	ID               string                  `json:"id"`
	Version          int                     `json:"version"`
	Title            string                  `json:"title"`
	Description      string                  `json:"description"`
	TimeLimitMinutes *int                    `json:"timeLimitMinutes"`
	ScoringMode      string                  `json:"scoringMode"`
	Questions        []PlacementTestQuestion `json:"questions"`
	Bands            []PlacementTestBand     `json:"bands"`
	MaxScore         int                     `json:"maxScore"`
	PublishedAt      time.Time               `json:"publishedAt"`
}

type PlacementTestStats struct {
	TotalAttempts     int      `json:"totalAttempts"`
	SubmittedAttempts int      `json:"submittedAttempts"`
	AvgScore          *float64 `json:"avgScore"`
}

type AdminPlacementTest struct {
	Active           bool                      `json:"active"`
	BeginnerCourseID *string                   `json:"beginnerCourseId"`
	PublishedVersion *int                      `json:"publishedVersion"`
	Draft            PlacementTestDraft        `json:"draft"`
	Published        *PlacementTestVersionInfo `json:"published"`
	Stats            PlacementTestStats        `json:"stats"`
	UpdatedAt        *time.Time                `json:"updatedAt"`
}

// Student-safe DTOs intentionally omit IsCorrect and Bands so answer keys never serialize.

type StudentPlacementOption struct {
	ID       string  `json:"id"`
	Text     string  `json:"text"`
	ImageURL *string `json:"imageUrl,omitempty"`
}

type StudentPlacementQuestion struct {
	ID            string                   `json:"id"`
	Prompt        string                   `json:"prompt"`
	Passage       string                   `json:"passage,omitempty"`
	Points        int                      `json:"points"`
	ImageURL      *string                  `json:"imageUrl,omitempty"`
	ImageAlt      string                   `json:"imageAlt,omitempty"`
	AudioURL      *string                  `json:"audioUrl,omitempty"`
	MaxAudioPlays *int                     `json:"maxAudioPlays,omitempty"`
	Options       []StudentPlacementOption `json:"options"`
}

type PlacementCourseRef struct {
	ID        string  `json:"id"`
	LevelCode *string `json:"levelCode"`
	Title     string  `json:"title"`
}

type PlacementTestResult struct {
	AttemptID         string    `json:"attemptId"`
	Score             int       `json:"score"`
	MaxScore          int       `json:"maxScore"`
	PlacedCourseID    string    `json:"placedCourseId"`
	PlacedLevelCode   *string   `json:"placedLevelCode"`
	PlacedCourseTitle string    `json:"placedCourseTitle"`
	SubmittedAt       time.Time `json:"submittedAt"`
}

type PlacementTestExpiredAttempt struct {
	AttemptID     string `json:"attemptId"`
	AnsweredCount int    `json:"answeredCount"`
	QuestionCount int    `json:"questionCount"`
	CanRetake     bool   `json:"canRetake"`
}

type PlacementTestStudentInfo struct {
	Available        bool                         `json:"available"`
	HasAudio         bool                         `json:"hasAudio"`
	Title            string                       `json:"title"`
	Description      string                       `json:"description"`
	QuestionCount    int                          `json:"questionCount"`
	TimeLimitMinutes *int                         `json:"timeLimitMinutes"`
	BeginnerCourse   *PlacementCourseRef          `json:"beginnerCourse"`
	ActiveAttemptID  *string                      `json:"activeAttemptId"`
	ExpiredAttempt   *PlacementTestExpiredAttempt `json:"expiredAttempt"`
	RetakeBlocked    bool                         `json:"retakeBlocked"`
	LatestResult     *PlacementTestResult         `json:"latestResult"`
}

type PlacementTestAttempt struct {
	ID               string                     `json:"id"`
	Version          int                        `json:"version"`
	Title            string                     `json:"title"`
	Description      string                     `json:"description"`
	TimeLimitMinutes *int                       `json:"timeLimitMinutes"`
	Status           string                     `json:"status"`
	Answers          map[string]string          `json:"answers"`
	AudioPlays       map[string]int             `json:"audioPlays"`
	StartedAt        time.Time                  `json:"startedAt"`
	ExpiresAt        *time.Time                 `json:"expiresAt"`
	ServerTime       time.Time                  `json:"serverTime"`
	Questions        []StudentPlacementQuestion `json:"questions"`
}

type BeginnerPlacementResult struct {
	PlacedCourseID    string  `json:"placedCourseId"`
	PlacedLevelCode   *string `json:"placedLevelCode"`
	PlacedCourseTitle string  `json:"placedCourseTitle"`
}

type PlacementAttemptReviewItem struct {
	QuestionID       string                `json:"questionId"`
	Prompt           string                `json:"prompt"`
	Passage          string                `json:"passage,omitempty"`
	ImageURL         *string               `json:"imageUrl,omitempty"`
	ImageAlt         string                `json:"imageAlt,omitempty"`
	AudioURL         *string               `json:"audioUrl,omitempty"`
	Points           int                   `json:"points"`
	EarnedPoints     int                   `json:"earnedPoints"`
	SelectedOptionID *string               `json:"selectedOptionId"`
	CorrectOptionID  string                `json:"correctOptionId"`
	IsCorrect        bool                  `json:"isCorrect"`
	Options          []PlacementTestOption `json:"options"`
}

type PlacementTestAttemptDetail struct {
	ID                string                       `json:"id"`
	StudentID         string                       `json:"studentId"`
	StudentName       string                       `json:"studentName"`
	Version           int                          `json:"version"`
	Status            string                       `json:"status"`
	Score             *int                         `json:"score"`
	MaxScore          int                          `json:"maxScore"`
	PlacedCourseID    *string                      `json:"placedCourseId"`
	PlacedLevelCode   *string                      `json:"placedLevelCode"`
	PlacedCourseTitle *string                      `json:"placedCourseTitle"`
	StartedAt         time.Time                    `json:"startedAt"`
	SubmittedAt       *time.Time                   `json:"submittedAt"`
	Items             []PlacementAttemptReviewItem `json:"items"`
}

/* ───────────── Media Helpers ───────────── */

func mediaKindForKey(key string) string {
	ext := strings.ToLower(path.Ext(key))
	if slices.Contains(placementImageExts, ext) {
		return "image"
	}
	if slices.Contains(placementAudioExts, ext) {
		return "audio"
	}
	return ""
}

func validateMediaKey(ptr *string, expectedKind, field string) (*string, error) {
	if ptr == nil {
		return nil, nil
	}
	k := strings.TrimSpace(*ptr)
	if k == "" {
		return nil, nil
	}
	if !placementMediaKeyRE.MatchString(k) {
		return nil, httpx.BadRequest(field + " must come from POST /admin/v1/training/placement-test/uploads")
	}
	if mediaKindForKey(k) != expectedKind {
		return nil, httpx.BadRequest(field + " must be a valid " + expectedKind + " file")
	}
	return &k, nil
}

func sniffMatchesKind(head []byte, ext, kind string) bool {
	if len(head) == 0 {
		return false
	}
	switch kind {
	case "image":
		switch ext {
		case ".jpg", ".jpeg":
			return len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF
		case ".png":
			return len(head) >= 8 && bytes.Equal(head[:8], []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A})
		case ".webp":
			return len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP"))
		}
	case "audio":
		switch ext {
		case ".mp3":
			if len(head) >= 3 && bytes.Equal(head[:3], []byte("ID3")) {
				return true
			}
			// MPEG audio frame sync: 11 set bits.
			return len(head) >= 2 && head[0] == 0xFF && (head[1]&0xE0) == 0xE0
		case ".m4a":
			return len(head) >= 8 && bytes.Equal(head[4:8], []byte("ftyp"))
		case ".wav":
			return len(head) >= 12 && bytes.Equal(head[:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WAVE"))
		}
	}
	return false
}

func (m *Module) verifyPlacementMediaKey(ctx context.Context, key, expectedKind string) error {
	if !storage.Configured(m.d.Storage) {
		return nil
	}
	maxSize := int64(maxPlacementImageSize)
	if expectedKind == "audio" {
		maxSize = maxPlacementAudioSize
	}
	size, err := m.d.Storage.Size(ctx, key)
	if err != nil {
		return httpx.BadRequest("uploaded media not found: " + key)
	}
	if size <= 0 || size > maxSize {
		return httpx.BadRequest(fmt.Sprintf("media file %s exceeds %d MiB limit", key, maxSize>>20))
	}
	rc, _, err := m.d.Storage.Open(ctx, key)
	if err != nil {
		return httpx.BadRequest("cannot read uploaded media: " + key)
	}
	defer rc.Close() //nolint:errcheck
	head := make([]byte, 512)
	n, err := io.ReadFull(rc, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return httpx.BadRequest("cannot verify media content: " + key)
	}
	ext := strings.ToLower(path.Ext(key))
	if !sniffMatchesKind(head[:n], ext, expectedKind) {
		return httpx.BadRequest("uploaded media content does not match file type: " + key)
	}
	return nil
}

func placementMediaContentType(key string) string {
	switch strings.ToLower(path.Ext(key)) {
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	case ".mp3":
		return "audio/mpeg"
	case ".m4a":
		return "audio/mp4"
	case ".wav":
		return "audio/wav"
	default:
		return "application/octet-stream"
	}
}

func (m *Module) hydrateMediaURL(ctx context.Context, key *string, ttl time.Duration) *string {
	if key == nil || *key == "" || !storage.Configured(m.d.Storage) {
		return nil
	}
	u, err := m.d.Storage.PresignGetWithType(ctx, *key, ttl, placementMediaContentType(*key))
	if err != nil {
		slog.DebugContext(ctx, "placement media presign", "key", *key, "err", err)
		return nil
	}
	return &u
}

func (m *Module) hydrateQuestions(ctx context.Context, qs []PlacementTestQuestion, ttl time.Duration) []PlacementTestQuestion {
	if qs == nil {
		return []PlacementTestQuestion{}
	}
	out := make([]PlacementTestQuestion, len(qs))
	for i, q := range qs {
		cp := q
		cp.ImageURL = m.hydrateMediaURL(ctx, q.ImageKey, ttl)
		cp.AudioURL = m.hydrateMediaURL(ctx, q.AudioKey, ttl)
		opts := make([]PlacementTestOption, len(q.Options))
		for j, opt := range q.Options {
			co := opt
			co.ImageURL = m.hydrateMediaURL(ctx, opt.ImageKey, ttl)
			opts[j] = co
		}
		cp.Options = opts
		out[i] = cp
	}
	return out
}

func shuffleStudentOptions(attemptID, questionID string, opts []StudentPlacementOption) []StudentPlacementOption {
	if len(opts) <= 1 {
		return opts
	}
	seed := sha256.Sum256([]byte(attemptID + ":" + questionID))
	rng := rand.New(rand.NewChaCha8(seed))
	rng.Shuffle(len(opts), func(i, j int) {
		opts[i], opts[j] = opts[j], opts[i]
	})
	return opts
}

func (m *Module) toStudentQuestions(ctx context.Context, attemptID string, qs []PlacementTestQuestion, timeLimitMinutes *int) []StudentPlacementQuestion {
	ttl := minStudentMediaURLTTL
	if timeLimitMinutes != nil && *timeLimitMinutes > 0 {
		candidate := time.Duration(*timeLimitMinutes)*time.Minute + 30*time.Minute
		if candidate > ttl {
			ttl = candidate
		}
	}
	out := make([]StudentPlacementQuestion, len(qs))
	for i, q := range qs {
		opts := make([]StudentPlacementOption, len(q.Options))
		for j, opt := range q.Options {
			opts[j] = StudentPlacementOption{
				ID:       opt.ID,
				Text:     opt.Text,
				ImageURL: m.hydrateMediaURL(ctx, opt.ImageKey, ttl),
			}
		}
		opts = shuffleStudentOptions(attemptID, q.ID, opts)
		out[i] = StudentPlacementQuestion{
			ID:            q.ID,
			Prompt:        q.Prompt,
			Passage:       q.Passage,
			Points:        q.Points,
			ImageURL:      m.hydrateMediaURL(ctx, q.ImageKey, ttl),
			ImageAlt:      q.ImageAlt,
			AudioURL:      m.hydrateMediaURL(ctx, q.AudioKey, ttl),
			MaxAudioPlays: q.MaxAudioPlays,
			Options:       opts,
		}
	}
	return out
}

/* ───────────── Validation & Scoring Helpers ───────────── */

func emptyDraft() PlacementTestDraft {
	return PlacementTestDraft{
		Title:       "",
		Description: "",
		ScoringMode: "score_bands",
		Questions:   []PlacementTestQuestion{},
		Bands:       []PlacementTestBand{},
	}
}

func normalizeDraft(in PlacementTestDraft, strict bool) (PlacementTestDraft, int, error) {
	out := PlacementTestDraft{
		Title:            clipText(in.Title, 200),
		Description:      clipText(in.Description, 2000),
		TimeLimitMinutes: in.TimeLimitMinutes,
		ScoringMode:      strings.TrimSpace(in.ScoringMode),
		Questions:        []PlacementTestQuestion{},
		Bands:            []PlacementTestBand{},
	}
	if out.ScoringMode == "" {
		out.ScoringMode = "score_bands"
	}
	if out.ScoringMode != "score_bands" {
		return out, 0, httpx.BadRequest("scoringMode must be score_bands")
	}
	if out.TimeLimitMinutes != nil && (*out.TimeLimitMinutes < 1 || *out.TimeLimitMinutes > 180) {
		return out, 0, httpx.BadRequest("timeLimitMinutes must be between 1 and 180")
	}
	if strict && out.Title == "" {
		return out, 0, httpx.BadRequest("title is required to publish")
	}
	if len(in.Questions) > maxPlacementQuestions {
		return out, 0, httpx.BadRequest(fmt.Sprintf("at most %d questions are allowed", maxPlacementQuestions))
	}
	if strict && len(in.Questions) == 0 {
		return out, 0, httpx.BadRequest("at least one question is required to publish")
	}

	seenQ := make(map[string]bool, len(in.Questions))
	maxScore := 0
	for i, q := range in.Questions {
		prefix := fmt.Sprintf("questions[%d]", i)
		qID := strings.TrimSpace(q.ID)
		if qID == "" {
			qID = uuid.NewString()
		} else if parsed, err := uuid.Parse(qID); err != nil {
			return out, 0, httpx.BadRequest(prefix + ".id must be a valid uuid")
		} else {
			qID = parsed.String()
		}
		if seenQ[qID] {
			return out, 0, httpx.BadRequest("duplicate question id: " + qID)
		}
		seenQ[qID] = true

		imgKey, err := validateMediaKey(q.ImageKey, "image", prefix+".imageKey")
		if err != nil {
			return out, 0, err
		}
		audioKey, err := validateMediaKey(q.AudioKey, "audio", prefix+".audioKey")
		if err != nil {
			return out, 0, err
		}
		targetCourseID, err := parseOptionalUUID(q.TargetCourseID, prefix+".targetCourseId")
		if err != nil {
			return out, 0, err
		}
		if q.MaxAudioPlays != nil && (*q.MaxAudioPlays < 1 || *q.MaxAudioPlays > 10) {
			return out, 0, httpx.BadRequest(prefix + ".maxAudioPlays must be between 1 and 10")
		}
		pts := q.Points
		if pts == 0 && !strict {
			pts = 1
		}
		if pts < 1 || pts > 100 {
			return out, 0, httpx.BadRequest(prefix + ".points must be between 1 and 100")
		}
		prompt := clipText(q.Prompt, 1000)
		passage := clipText(q.Passage, 4000)
		imageAlt := clipText(q.ImageAlt, 300)
		if strict && prompt == "" && imgKey == nil && audioKey == nil {
			return out, 0, httpx.BadRequest(prefix + " must have a prompt, image, or audio")
		}
		if len(q.Options) > maxPlacementOptions {
			return out, 0, httpx.BadRequest(fmt.Sprintf("%s allows at most %d options", prefix, maxPlacementOptions))
		}
		if strict && len(q.Options) < 2 {
			return out, 0, httpx.BadRequest(prefix + " must have at least 2 options")
		}

		seenOpt := make(map[string]bool, len(q.Options))
		correctCount := 0
		opts := make([]PlacementTestOption, 0, len(q.Options))
		for j, opt := range q.Options {
			op := fmt.Sprintf("%s.options[%d]", prefix, j)
			optID := strings.TrimSpace(opt.ID)
			if optID == "" {
				optID = uuid.NewString()
			} else if parsed, err := uuid.Parse(optID); err != nil {
				return out, 0, httpx.BadRequest(op + ".id must be a valid uuid")
			} else {
				optID = parsed.String()
			}
			if seenOpt[optID] {
				return out, 0, httpx.BadRequest("duplicate option id: " + optID)
			}
			seenOpt[optID] = true

			optImgKey, err := validateMediaKey(opt.ImageKey, "image", op+".imageKey")
			if err != nil {
				return out, 0, err
			}
			optText := clipText(opt.Text, 500)
			if strict && optText == "" && optImgKey == nil {
				return out, 0, httpx.BadRequest(op + " must have text or an image")
			}
			if opt.IsCorrect {
				correctCount++
			}
			opts = append(opts, PlacementTestOption{
				ID:        optID,
				Text:      optText,
				ImageKey:  optImgKey,
				IsCorrect: opt.IsCorrect,
			})
		}
		if strict && correctCount != 1 {
			return out, 0, httpx.BadRequest(prefix + " must have exactly one correct option")
		}
		maxScore += pts
		out.Questions = append(out.Questions, PlacementTestQuestion{
			ID:             qID,
			Prompt:         prompt,
			Passage:        passage,
			Points:         pts,
			TargetCourseID: targetCourseID,
			ImageKey:       imgKey,
			ImageAlt:       imageAlt,
			AudioKey:       audioKey,
			MaxAudioPlays:  q.MaxAudioPlays,
			Options:        opts,
		})
	}

	bands := make([]PlacementTestBand, 0, len(in.Bands))
	for i, b := range in.Bands {
		bp := fmt.Sprintf("bands[%d]", i)
		cid := strings.TrimSpace(b.CourseID)
		if cid == "" && !strict {
			bands = append(bands, PlacementTestBand{MinScore: b.MinScore, MaxScore: b.MaxScore, CourseID: ""})
			continue
		}
		parsed, err := uuid.Parse(cid)
		if err != nil {
			return out, 0, httpx.BadRequest(bp + ".courseId must be a valid uuid")
		}
		if b.MinScore < 0 || b.MaxScore < b.MinScore {
			return out, 0, httpx.BadRequest(bp + " has an invalid score range")
		}
		bands = append(bands, PlacementTestBand{
			MinScore: b.MinScore,
			MaxScore: b.MaxScore,
			CourseID: parsed.String(),
		})
	}
	if strict {
		if len(bands) == 0 {
			return out, 0, httpx.BadRequest("at least one score band is required to publish")
		}
		sort.Slice(bands, func(i, j int) bool {
			if bands[i].MinScore != bands[j].MinScore {
				return bands[i].MinScore < bands[j].MinScore
			}
			return bands[i].MaxScore < bands[j].MaxScore
		})
		if bands[0].MinScore != 0 {
			return out, 0, httpx.BadRequest("score bands must start at 0")
		}
		for i := 1; i < len(bands); i++ {
			if bands[i].MinScore != bands[i-1].MaxScore+1 {
				return out, 0, httpx.BadRequest("score bands must be contiguous with no gaps or overlaps")
			}
		}
		if bands[len(bands)-1].MaxScore != maxScore {
			return out, 0, httpx.BadRequest(fmt.Sprintf("score bands must cover up to maxScore (%d)", maxScore))
		}
	}
	out.Bands = bands
	return out, maxScore, nil
}

func (m *Module) verifyDraftMedia(ctx context.Context, d PlacementTestDraft) error {
	checked := map[string]bool{}
	check := func(key *string, kind string) error {
		if key == nil || *key == "" || checked[*key] {
			return nil
		}
		checked[*key] = true
		return m.verifyPlacementMediaKey(ctx, *key, kind)
	}
	for _, q := range d.Questions {
		if err := check(q.ImageKey, "image"); err != nil {
			return err
		}
		if err := check(q.AudioKey, "audio"); err != nil {
			return err
		}
		for _, opt := range q.Options {
			if err := check(opt.ImageKey, "image"); err != nil {
				return err
			}
		}
	}
	return nil
}

func validateAnswersMap(qs []PlacementTestQuestion, raw map[string]string) (map[string]string, error) {
	if len(raw) == 0 {
		return map[string]string{}, nil
	}
	qOpts := make(map[string]map[string]bool, len(qs))
	for _, q := range qs {
		set := make(map[string]bool, len(q.Options))
		for _, opt := range q.Options {
			set[opt.ID] = true
		}
		qOpts[q.ID] = set
	}
	clean := make(map[string]string, len(raw))
	for qID, optID := range raw {
		opts, ok := qOpts[qID]
		if !ok {
			return nil, httpx.BadRequest("unknown questionId in answers: " + qID)
		}
		if strings.TrimSpace(optID) == "" {
			continue
		}
		if !opts[optID] {
			return nil, httpx.BadRequest("unknown optionId for question: " + qID)
		}
		clean[qID] = optID
	}
	return clean, nil
}

func validateAudioPlaysMap(qs []PlacementTestQuestion, raw map[string]int) (map[string]int, error) {
	if len(raw) == 0 {
		return map[string]int{}, nil
	}
	audioQs := make(map[string]bool, len(qs))
	for _, q := range qs {
		if q.AudioKey != nil && *q.AudioKey != "" {
			audioQs[q.ID] = true
		}
	}
	clean := make(map[string]int, len(raw))
	for qID, count := range raw {
		if !audioQs[qID] {
			continue
		}
		if count < 0 || count > 1000 {
			return nil, httpx.BadRequest("invalid audio play count for question: " + qID)
		}
		clean[qID] = count
	}
	return clean, nil
}

func decodeAudioPlays(raw []byte) map[string]int {
	out := map[string]int{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &out)
	}
	if out == nil {
		return map[string]int{}
	}
	return out
}

func scoreAttempt(qs []PlacementTestQuestion, answers map[string]string) int {
	score := 0
	for _, q := range qs {
		chosen := answers[q.ID]
		if chosen == "" {
			continue
		}
		for _, opt := range q.Options {
			if opt.ID == chosen && opt.IsCorrect {
				score += q.Points
				break
			}
		}
	}
	return score
}

func resolveBandCourseID(ctx context.Context, tx pgx.Tx, bands []PlacementTestBand, score int) (PlacementCourseRef, error) {
	var targetID string
	for _, b := range bands {
		if score >= b.MinScore && score <= b.MaxScore {
			targetID = b.CourseID
			break
		}
	}
	if targetID == "" && len(bands) > 0 {
		if score < bands[0].MinScore {
			targetID = bands[0].CourseID
		} else {
			targetID = bands[len(bands)-1].CourseID
		}
	}
	var ref PlacementCourseRef
	if targetID != "" {
		err := tx.QueryRow(ctx, `
			select id, level_code, title from app.courses
			where id = $1 and active = true and deleted_at is null`, targetID).
			Scan(&ref.ID, &ref.LevelCode, &ref.Title)
		if err == nil {
			return ref, nil
		}
		if !db.IsNoRows(err) {
			return ref, err
		}
		// Fallback if a previously published course was deactivated: pick nearest lower active course.
		err = tx.QueryRow(ctx, `
			select c.id, c.level_code, c.title
			from app.courses c
			where c.active = true and c.deleted_at is null
			  and c.sort_order <= coalesce((select sort_order from app.courses where id = $1), 0)
			order by c.sort_order desc, c.title asc
			limit 1`, targetID).Scan(&ref.ID, &ref.LevelCode, &ref.Title)
		if err == nil {
			return ref, nil
		}
		if !db.IsNoRows(err) {
			return ref, err
		}
	}
	err := tx.QueryRow(ctx, `
		select id, level_code, title from app.courses
		where active = true and deleted_at is null
		order by sort_order asc, title asc
		limit 1`).Scan(&ref.ID, &ref.LevelCode, &ref.Title)
	if db.IsNoRows(err) {
		return ref, httpx.NewError(http.StatusConflict, "test_unavailable", "no active courses available for placement")
	}
	return ref, err
}

func resolveBeginnerCourse(ctx context.Context, q interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}, preferredID *string) (*PlacementCourseRef, error) {
	if preferredID != nil && *preferredID != "" {
		var ref PlacementCourseRef
		err := q.QueryRow(ctx, `
			select id, level_code, title from app.courses
			where id = $1 and active = true and deleted_at is null`, *preferredID).
			Scan(&ref.ID, &ref.LevelCode, &ref.Title)
		if err == nil {
			return &ref, nil
		}
		if !db.IsNoRows(err) {
			return nil, err
		}
	}
	var ref PlacementCourseRef
	err := q.QueryRow(ctx, `
		select id, level_code, title from app.courses
		where active = true and deleted_at is null
		order by sort_order asc, title asc
		limit 1`).Scan(&ref.ID, &ref.LevelCode, &ref.Title)
	if db.IsNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &ref, nil
}

// expireOpenPlacementAttemptsTx closes any in_progress automated placement test attempts
// when placement state changes via beginner shortcut, staff override, or manual assessment.
func expireOpenPlacementAttemptsTx(ctx context.Context, tx pgx.Tx, studentID string) error {
	_, err := tx.Exec(ctx, `
		update app.placement_test_attempts
		set status = 'expired', updated_at = now()
		where student_id = $1 and status = 'in_progress'`, studentID)
	return err
}

// clearPlacementAttemptsTx resets open/expired placement attempts when staff explicitly allow a retake.
func clearPlacementAttemptsTx(ctx context.Context, tx pgx.Tx, studentID string) error {
	_, err := tx.Exec(ctx, `
		update app.placement_test_attempts
		set status = case when status = 'in_progress' then 'expired' else status end,
		    cleared_at = now(),
		    updated_at = now()
		where student_id = $1 and cleared_at is null`, studentID)
	return err
}

// courseInActivePlacementTest reports whether a course is currently referenced by an active
// placement test's beginner entry level or published score bands.
// Caller must already hold a lock on app.courses; this locks app.placement_tests FOR SHARE
// to prevent write-skew races with publish/activate (which lock courses FOR SHARE then placement_tests FOR UPDATE).
func courseInActivePlacementTest(ctx context.Context, tx pgx.Tx, courseID string) (bool, error) {
	var testID string
	err := tx.QueryRow(ctx, `
		select id from app.placement_tests where slug = $1 for share`, placementTestSlug).Scan(&testID)
	if db.IsNoRows(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var inUse bool
	err = tx.QueryRow(ctx, `
		select exists (
			select 1
			from app.placement_tests pt
			left join app.placement_test_versions ptv
			  on ptv.test_id = pt.id and ptv.version = pt.published_version
			where pt.id = $1
			  and (
			    pt.beginner_course_id = $2::uuid
			    or (
			      pt.active = true
			      and ptv.id is not null
			      and exists (
			        select 1 from jsonb_array_elements(ptv.bands) as b
			        where b->>'courseId' = $2::text
			      )
			    )
			  )
		)`, testID, courseID).Scan(&inUse)
	return inUse, err
}

/* ───────────── Admin Queries & Handlers ───────────── */

func (m *Module) loadAdminPlacementTest(ctx context.Context) (AdminPlacementTest, error) {
	out := AdminPlacementTest{
		Draft: emptyDraft(),
	}
	var (
		testID    string
		draftRaw  []byte
		updatedAt time.Time
	)
	err := m.d.DB.QueryRow(ctx, `
		select id, active, beginner_course_id, published_version, draft, updated_at
		from app.placement_tests
		where slug = $1`, placementTestSlug).
		Scan(&testID, &out.Active, &out.BeginnerCourseID, &out.PublishedVersion, &draftRaw, &updatedAt)
	if db.IsNoRows(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.UpdatedAt = &updatedAt
	if len(draftRaw) > 0 {
		var d PlacementTestDraft
		if err := json.Unmarshal(draftRaw, &d); err == nil {
			if d.ScoringMode == "" {
				d.ScoringMode = "score_bands"
			}
			d.Questions = m.hydrateQuestions(ctx, d.Questions, adminMediaURLTTL)
			if d.Bands == nil {
				d.Bands = []PlacementTestBand{}
			}
			out.Draft = d
		}
	}
	if out.PublishedVersion != nil {
		var v PlacementTestVersionInfo
		var qRaw, bRaw []byte
		err = m.d.DB.QueryRow(ctx, `
			select id, version, title, description, time_limit_minutes, scoring_mode,
			       questions, bands, max_score, published_at
			from app.placement_test_versions
			where test_id = $1 and version = $2`, testID, *out.PublishedVersion).
			Scan(&v.ID, &v.Version, &v.Title, &v.Description, &v.TimeLimitMinutes, &v.ScoringMode,
				&qRaw, &bRaw, &v.MaxScore, &v.PublishedAt)
		if err == nil {
			if err := json.Unmarshal(qRaw, &v.Questions); err != nil {
				return out, err
			}
			if err := json.Unmarshal(bRaw, &v.Bands); err != nil {
				return out, err
			}
			v.Questions = m.hydrateQuestions(ctx, v.Questions, adminMediaURLTTL)
			if v.Bands == nil {
				v.Bands = []PlacementTestBand{}
			}
			out.Published = &v
		} else if !db.IsNoRows(err) {
			return out, err
		}
	}
	if err := m.d.DB.QueryRow(ctx, `
		select count(*)::int,
		       count(*) filter (where pta.status = 'submitted')::int,
		       avg(pta.score) filter (where pta.status = 'submitted')::double precision
		from app.placement_test_attempts pta
		join app.placement_test_versions ptv on ptv.id = pta.version_id
		where ptv.test_id = $1`, testID).
		Scan(&out.Stats.TotalAttempts, &out.Stats.SubmittedAttempts, &out.Stats.AvgScore); err != nil {
		return out, err
	}
	return out, nil
}

func (m *Module) adminGetPlacementTest(w http.ResponseWriter, r *http.Request) error {
	out, err := m.loadAdminPlacementTest(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminUploadPlacementTestMedia(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var in struct {
		Filename  string `json:"filename"`
		Kind      string `json:"kind"`
		SizeBytes int64  `json:"sizeBytes"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	in.Kind = strings.TrimSpace(in.Kind)
	ext := strings.ToLower(path.Ext(in.Filename))
	switch in.Kind {
	case "image":
		if !slices.Contains(placementImageExts, ext) {
			return httpx.BadRequest("upload a .jpg, .jpeg, .png, or .webp image")
		}
		if in.SizeBytes < 0 || in.SizeBytes > maxPlacementImageSize {
			return httpx.BadRequest("image must be at most 5 MiB")
		}
	case "audio":
		if !slices.Contains(placementAudioExts, ext) {
			return httpx.BadRequest("upload an .mp3, .m4a, or .wav audio file")
		}
		if in.SizeBytes < 0 || in.SizeBytes > maxPlacementAudioSize {
			return httpx.BadRequest("audio must be at most 10 MiB")
		}
	default:
		return httpx.BadRequest("kind must be image or audio")
	}

	key := storage.Key("training-tests", p.AccountID, in.Filename)
	url, err := m.d.Storage.PresignPut(r.Context(), key, 15*time.Minute)
	if err != nil {
		slog.ErrorContext(r.Context(), "placement media presign put failed", "key", key, "err", err)
		return httpx.NewError(http.StatusServiceUnavailable, "storage_unavailable", "storage service unavailable")
	}
	return httpx.OK(w, map[string]string{"key": key, "url": url})
}

func (m *Module) adminPutPlacementTestDraft(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var raw map[string]json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	var (
		hasBeginner bool
		beginnerID  *string
	)
	if v, ok := raw["beginnerCourseId"]; ok {
		hasBeginner = true
		if strings.TrimSpace(string(v)) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return httpx.BadRequest("beginnerCourseId must be a uuid or null")
			}
			parsed, err := parseOptionalUUID(&s, "beginnerCourseId")
			if err != nil {
				return err
			}
			beginnerID = parsed
		}
		delete(raw, "beginnerCourseId")
	}
	rebuilt, err := json.Marshal(raw)
	if err != nil {
		return err
	}
	var in PlacementTestDraft
	if err := json.Unmarshal(rebuilt, &in); err != nil {
		return httpx.BadRequest("invalid draft payload")
	}
	clean, _, err := normalizeDraft(in, false)
	if err != nil {
		return err
	}
	draftJSON, err := json.Marshal(clean)
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	if hasBeginner && beginnerID != nil {
		var ok bool
		if err := tx.QueryRow(r.Context(), `
			select exists (select 1 from app.courses where id = $1 and active = true and deleted_at is null)`,
			*beginnerID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.BadRequest("beginnerCourseId must reference an active course")
		}
	}

	var testID string
	if err := tx.QueryRow(r.Context(), `
		insert into app.placement_tests (slug, beginner_course_id, draft, updated_by)
		values ($1, $2, $3, $4)
		on conflict (slug) do update
		  set draft = excluded.draft,
		      beginner_course_id = case when $5 then excluded.beginner_course_id else app.placement_tests.beginner_course_id end,
		      updated_by = excluded.updated_by,
		      updated_at = now()
		returning id`, placementTestSlug, beginnerID, draftJSON, p.AccountID, hasBeginner).Scan(&testID); err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.placement_test.draft", "training:placement_test:"+testID, map[string]any{
		"title":     clean.Title,
		"questions": len(clean.Questions),
		"bands":     len(clean.Bands),
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	out, err := m.loadAdminPlacementTest(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminPublishPlacementTest(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var rawBody map[string]json.RawMessage
	if err := httpx.DecodeOptional(r, &rawBody); err != nil {
		return err
	}
	var (
		hasActive   bool
		activeVal   bool
		hasDraft    bool
		draftInput  PlacementTestDraft
		hasBeginner bool
		beginnerIn  *string
	)
	if v, ok := rawBody["active"]; ok && strings.TrimSpace(string(v)) != "null" {
		hasActive = true
		if err := json.Unmarshal(v, &activeVal); err != nil {
			return httpx.BadRequest("active must be a boolean")
		}
	}
	if v, ok := rawBody["draft"]; ok && strings.TrimSpace(string(v)) != "null" {
		hasDraft = true
		if err := json.Unmarshal(v, &draftInput); err != nil {
			return httpx.BadRequest("invalid draft payload")
		}
	}
	if v, ok := rawBody["beginnerCourseId"]; ok {
		hasBeginner = true
		if strings.TrimSpace(string(v)) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return httpx.BadRequest("beginnerCourseId must be a uuid or null")
			}
			parsed, err := parseOptionalUUID(&s, "beginnerCourseId")
			if err != nil {
				return err
			}
			beginnerIn = parsed
		}
	}

	// Pre-read stored draft and beginner course outside the transaction so S3 media verification
	// never holds a Postgres connection or row lock.
	var (
		preHasRow       bool
		preBeginnerID   *string
		preReadDraftRaw []byte
	)
	err := m.d.DB.QueryRow(r.Context(), `
		select beginner_course_id, draft
		from app.placement_tests
		where slug = $1`, placementTestSlug).
		Scan(&preBeginnerID, &preReadDraftRaw)
	if err == nil {
		preHasRow = true
	} else if !db.IsNoRows(err) {
		return err
	}

	var rawDraft PlacementTestDraft
	if hasDraft {
		rawDraft = draftInput
	} else if preHasRow && len(preReadDraftRaw) > 0 {
		if err := json.Unmarshal(preReadDraftRaw, &rawDraft); err != nil {
			return httpx.BadRequest("stored draft is invalid")
		}
	} else {
		return httpx.BadRequest("save a draft or include draft in the publish request")
	}

	clean, maxScore, err := normalizeDraft(rawDraft, true)
	if err != nil {
		return err
	}

	if err := m.verifyDraftMedia(r.Context(), clean); err != nil {
		return err
	}

	courseSet := map[string]bool{}
	for _, b := range clean.Bands {
		courseSet[b.CourseID] = true
	}
	if hasBeginner {
		if beginnerIn != nil && *beginnerIn != "" {
			courseSet[*beginnerIn] = true
		}
	} else if preBeginnerID != nil && *preBeginnerID != "" {
		courseSet[*preBeginnerID] = true
	}
	courseIDs := make([]string, 0, len(courseSet))
	for id := range courseSet {
		courseIDs = append(courseIDs, id)
	}
	sort.Strings(courseIDs)

	draftJSON, err := json.Marshal(clean)
	if err != nil {
		return err
	}
	questionsJSON, err := json.Marshal(clean.Questions)
	if err != nil {
		return err
	}
	bandsJSON, err := json.Marshal(clean.Bands)
	if err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Consistent lock order with adminPatchCourse: lock app.courses FOR SHARE first, then app.placement_tests FOR UPDATE.
	if len(courseIDs) > 0 {
		var activeCount int
		if err := tx.QueryRow(r.Context(), `
			select count(*)::int from (
				select id from app.courses
				where id = any($1::uuid[]) and active = true and deleted_at is null
				order by id
				for share
			) c`, courseIDs).Scan(&activeCount); err != nil {
			return err
		}
		if activeCount != len(courseIDs) {
			return httpx.BadRequest("all score band courses and beginner course must be active")
		}
	}

	if _, err := tx.Exec(r.Context(), `
		insert into app.placement_tests (slug) values ($1) on conflict (slug) do nothing`,
		placementTestSlug); err != nil {
		return err
	}

	var (
		testID           string
		curActive        bool
		beginnerCourseID *string
		curVersion       *int
		storedDraftRaw   []byte
	)
	if err := tx.QueryRow(r.Context(), `
		select id, active, beginner_course_id, published_version, draft
		from app.placement_tests
		where slug = $1
		for update`, placementTestSlug).
		Scan(&testID, &curActive, &beginnerCourseID, &curVersion, &storedDraftRaw); err != nil {
		return err
	}

	if !hasDraft && !bytes.Equal(storedDraftRaw, preReadDraftRaw) {
		return httpx.NewError(http.StatusConflict, "draft_changed", "draft was modified concurrently; retry publish")
	}
	finalBeginner := beginnerCourseID
	if hasBeginner {
		finalBeginner = beginnerIn
	}
	if finalBeginner != nil && *finalBeginner != "" && !courseSet[*finalBeginner] {
		var ok bool
		if err := tx.QueryRow(r.Context(), `
			select exists (select 1 from app.courses where id = $1 and active = true and deleted_at is null)`,
			*finalBeginner).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return httpx.BadRequest("all score band courses and beginner course must be active")
		}
	}

	nextVersion := 1
	if curVersion != nil {
		nextVersion = *curVersion + 1
	}
	nextActive := curActive
	if hasActive {
		nextActive = activeVal
	} else if curVersion == nil {
		nextActive = true
	}

	if _, err := tx.Exec(r.Context(), `
		update app.placement_tests
		set active = $2,
		    published_version = $3,
		    beginner_course_id = $4,
		    draft = $5,
		    updated_by = $6,
		    updated_at = now()
		where id = $1`, testID, nextActive, nextVersion, finalBeginner, draftJSON, p.AccountID); err != nil {
		return err
	}

	if _, err := tx.Exec(r.Context(), `
		insert into app.placement_test_versions
			(test_id, version, title, description, time_limit_minutes, scoring_mode, questions, bands, max_score, published_by)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
		testID, nextVersion, clean.Title, clean.Description, clean.TimeLimitMinutes,
		clean.ScoringMode, questionsJSON, bandsJSON, maxScore, p.AccountID); err != nil {
		return err
	}

	if err := audit.Log(r.Context(), tx, p.AccountID, "training.placement_test.publish", "training:placement_test:"+testID, map[string]any{
		"version":   nextVersion,
		"active":    nextActive,
		"title":     clean.Title,
		"questions": len(clean.Questions),
		"maxScore":  maxScore,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	out, err := m.loadAdminPlacementTest(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminPatchPlacementTest(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var raw map[string]json.RawMessage
	if err := httpx.Decode(r, &raw); err != nil {
		return err
	}
	for k := range raw {
		if k != "active" && k != "beginnerCourseId" {
			return httpx.BadRequest("unknown field: " + k)
		}
	}
	var (
		hasActive   bool
		activeVal   bool
		hasBeginner bool
		beginnerID  *string
	)
	if v, ok := raw["active"]; ok {
		hasActive = true
		if strings.TrimSpace(string(v)) == "null" {
			return httpx.BadRequest("active must be a boolean")
		}
		if err := json.Unmarshal(v, &activeVal); err != nil {
			return httpx.BadRequest("active must be a boolean")
		}
	}
	if v, ok := raw["beginnerCourseId"]; ok {
		hasBeginner = true
		if strings.TrimSpace(string(v)) != "null" {
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return httpx.BadRequest("beginnerCourseId must be a uuid or null")
			}
			parsed, err := parseOptionalUUID(&s, "beginnerCourseId")
			if err != nil {
				return err
			}
			beginnerID = parsed
		}
	}
	if !hasActive && !hasBeginner {
		return httpx.BadRequest("nothing to update")
	}

	// Collect course IDs to lock FOR SHARE before locking app.placement_tests FOR UPDATE.
	courseSet := map[string]bool{}
	if hasBeginner && beginnerID != nil {
		courseSet[*beginnerID] = true
	}
	if hasActive && activeVal {
		var (
			preBeginner *string
			preBandsRaw []byte
		)
		err := m.d.DB.QueryRow(r.Context(), `
			select pt.beginner_course_id, ptv.bands
			from app.placement_tests pt
			left join app.placement_test_versions ptv
			  on ptv.test_id = pt.id and ptv.version = pt.published_version
			where pt.slug = $1`, placementTestSlug).
			Scan(&preBeginner, &preBandsRaw)
		if err != nil && !db.IsNoRows(err) {
			return err
		}
		if err == nil {
			if !hasBeginner && preBeginner != nil && *preBeginner != "" {
				courseSet[*preBeginner] = true
			}
			if len(preBandsRaw) > 0 {
				var preBands []PlacementTestBand
				if err := json.Unmarshal(preBandsRaw, &preBands); err == nil {
					for _, b := range preBands {
						if b.CourseID != "" {
							courseSet[b.CourseID] = true
						}
					}
				}
			}
		}
	}
	courseIDs := make([]string, 0, len(courseSet))
	for id := range courseSet {
		courseIDs = append(courseIDs, id)
	}
	sort.Strings(courseIDs)

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	lockedActive := map[string]bool{}
	if len(courseIDs) > 0 {
		rows, err := tx.Query(r.Context(), `
			select id from app.courses
			where id = any($1::uuid[]) and active = true and deleted_at is null
			order by id
			for share`, courseIDs)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			lockedActive[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
	}
	if hasBeginner && beginnerID != nil && !lockedActive[*beginnerID] {
		return httpx.BadRequest("beginnerCourseId must reference an active course")
	}

	if _, err := tx.Exec(r.Context(), `
		insert into app.placement_tests (slug) values ($1) on conflict (slug) do nothing`,
		placementTestSlug); err != nil {
		return err
	}

	var (
		testID       string
		curActive    bool
		curBeginner  *string
		curPublished *int
	)
	if err := tx.QueryRow(r.Context(), `
		select id, active, beginner_course_id, published_version
		from app.placement_tests
		where slug = $1
		for update`, placementTestSlug).
		Scan(&testID, &curActive, &curBeginner, &curPublished); err != nil {
		return err
	}

	nextActive := curActive
	if hasActive {
		if activeVal && curPublished == nil {
			return httpx.NewError(http.StatusConflict, "test_not_published", "publish the placement test before activating it")
		}
		nextActive = activeVal
	}
	nextBeginner := curBeginner
	if hasBeginner {
		nextBeginner = beginnerID
	}

	if nextActive {
		var bandsRaw []byte
		if err := tx.QueryRow(r.Context(), `
			select bands from app.placement_test_versions
			where test_id = $1 and version = $2`, testID, *curPublished).Scan(&bandsRaw); err != nil {
			return err
		}
		var bands []PlacementTestBand
		if err := json.Unmarshal(bandsRaw, &bands); err != nil {
			return err
		}
		neededSet := map[string]bool{}
		for _, b := range bands {
			if b.CourseID != "" {
				neededSet[b.CourseID] = true
			}
		}
		if nextBeginner != nil && *nextBeginner != "" {
			neededSet[*nextBeginner] = true
		}
		if len(neededSet) > 0 {
			neededIDs := make([]string, 0, len(neededSet))
			for id := range neededSet {
				neededIDs = append(neededIDs, id)
			}
			var activeCount int
			if err := tx.QueryRow(r.Context(), `
				select count(*)::int from app.courses
				where id = any($1::uuid[]) and active = true and deleted_at is null`, neededIDs).Scan(&activeCount); err != nil {
				return err
			}
			if activeCount != len(neededIDs) {
				return httpx.BadRequest("all score band courses and beginner course must be active")
			}
		}
	}

	if _, err := tx.Exec(r.Context(), `
		update app.placement_tests
		set active = $2,
		    beginner_course_id = $3,
		    updated_by = $4,
		    updated_at = now()
		where id = $1`, testID, nextActive, nextBeginner, p.AccountID); err != nil {
		return err
	}
	if err := audit.Log(r.Context(), tx, p.AccountID, "training.placement_test.update", "training:placement_test:"+testID, map[string]any{
		"beforeActive":           curActive,
		"afterActive":            nextActive,
		"beforeBeginnerCourseId": curBeginner,
		"afterBeginnerCourseId":  nextBeginner,
	}); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	out, err := m.loadAdminPlacementTest(r.Context())
	if err != nil {
		return err
	}
	return httpx.OK(w, out)
}

func (m *Module) adminGetPlacementTestAttempt(w http.ResponseWriter, r *http.Request) error {
	attemptID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var (
		out        PlacementTestAttemptDetail
		answersRaw []byte
		qRaw       []byte
	)
	err = m.d.DB.QueryRow(r.Context(), `
		select pta.id, pta.student_id, trim(s.first_name || ' ' || s.last_name),
		       ptv.version, pta.status, pta.score, pta.max_score,
		       pta.placed_course_id, pc.level_code, pc.title,
		       pta.started_at, pta.submitted_at, pta.answers, ptv.questions
		from app.placement_test_attempts pta
		join app.placement_test_versions ptv on ptv.id = pta.version_id
		join app.students s on s.account_id = pta.student_id
		left join app.courses pc on pc.id = pta.placed_course_id
		where pta.id = $1`, attemptID).
		Scan(&out.ID, &out.StudentID, &out.StudentName, &out.Version, &out.Status,
			&out.Score, &out.MaxScore, &out.PlacedCourseID, &out.PlacedLevelCode, &out.PlacedCourseTitle,
			&out.StartedAt, &out.SubmittedAt, &answersRaw, &qRaw)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	answers := map[string]string{}
	if len(answersRaw) > 0 {
		if err := json.Unmarshal(answersRaw, &answers); err != nil {
			return err
		}
	}
	var qs []PlacementTestQuestion
	if err := json.Unmarshal(qRaw, &qs); err != nil {
		return err
	}
	qs = m.hydrateQuestions(r.Context(), qs, adminMediaURLTTL)

	out.Items = make([]PlacementAttemptReviewItem, 0, len(qs))
	for _, q := range qs {
		var selected *string
		if s := answers[q.ID]; s != "" {
			selected = &s
		}
		correctID := ""
		isCorrect := false
		for _, opt := range q.Options {
			if opt.IsCorrect {
				correctID = opt.ID
				if selected != nil && *selected == opt.ID {
					isCorrect = true
				}
			}
		}
		earned := 0
		if isCorrect {
			earned = q.Points
		}
		out.Items = append(out.Items, PlacementAttemptReviewItem{
			QuestionID:       q.ID,
			Prompt:           q.Prompt,
			Passage:          q.Passage,
			ImageURL:         q.ImageURL,
			ImageAlt:         q.ImageAlt,
			AudioURL:         q.AudioURL,
			Points:           q.Points,
			EarnedPoints:     earned,
			SelectedOptionID: selected,
			CorrectOptionID:  correctID,
			IsCorrect:        isCorrect,
			Options:          q.Options,
		})
	}
	return httpx.OK(w, out)
}

/* ───────────── Student Handlers ───────────── */

func (m *Module) getStudentPlacementTest(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var out PlacementTestStudentInfo

	var (
		trainingStatus    string
		eligibleCourseID  *string
		eligibilitySource *string
		inAcademy         bool
		hasOpenEnrollment bool
		studentFound      bool
	)
	err := m.d.DB.QueryRow(r.Context(), `
		select s.training_status, ec.id, s.eligibility_source,
		       exists (
		           select 1 from app.student_programs sp
		           where sp.student_id = s.account_id and sp.group_id = 'academy' and sp.status = 'active'
		       ),
		       exists (
		           select 1 from app.enrollments e
		           join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
		           where e.student_id = s.account_id and e.status in ('pending', 'active', 'paused')
		       )
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null`, p.AccountID).
		Scan(&trainingStatus, &eligibleCourseID, &eligibilitySource, &inAcademy, &hasOpenEnrollment)
	if err == nil {
		studentFound = true
	} else if !db.IsNoRows(err) {
		return err
	}
	alreadyPlaced := eligibleCourseID != nil ||
		(eligibilitySource != nil && (*eligibilitySource == "exam_passed" || *eligibilitySource == "repeat_required")) ||
		hasOpenEnrollment
	canTake := studentFound && trainingStatus != "withdrawn" && inAcademy && !alreadyPlaced

	var (
		active           bool
		beginnerCourseID *string
		title            *string
		description      *string
		timeLimit        *int
		questionsRaw     []byte
	)
	err = m.d.DB.QueryRow(r.Context(), `
		select pt.active, pt.beginner_course_id,
		       ptv.title, ptv.description, ptv.time_limit_minutes, ptv.questions
		from app.placement_tests pt
		left join app.placement_test_versions ptv
		  on ptv.test_id = pt.id and ptv.version = pt.published_version
		where pt.slug = $1`, placementTestSlug).
		Scan(&active, &beginnerCourseID, &title, &description, &timeLimit, &questionsRaw)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	if err == nil && active && title != nil {
		var qs []PlacementTestQuestion
		if len(questionsRaw) > 0 {
			if err := json.Unmarshal(questionsRaw, &qs); err != nil {
				return err
			}
		}
		for _, q := range qs {
			if q.AudioKey != nil && *q.AudioKey != "" {
				out.HasAudio = true
				break
			}
		}
		out.Available = canTake && len(qs) > 0
		out.Title = *title
		if description != nil {
			out.Description = *description
		}
		out.QuestionCount = len(qs)
		out.TimeLimitMinutes = timeLimit
	}

	beginnerRef, err := resolveBeginnerCourse(r.Context(), m.d.DB, beginnerCourseID)
	if err != nil {
		return err
	}
	out.BeginnerCourse = beginnerRef

	if canTake {
		var activeAttemptID string
		err = m.d.DB.QueryRow(r.Context(), `
			select id from app.placement_test_attempts
			where student_id = $1 and status = 'in_progress' and cleared_at is null
			  and (expires_at is null or expires_at + interval '30 seconds' >= now())
			limit 1`, p.AccountID).Scan(&activeAttemptID)
		if err == nil {
			out.ActiveAttemptID = &activeAttemptID
		} else if !db.IsNoRows(err) {
			return err
		}

		var expiredCount int
		if err := m.d.DB.QueryRow(r.Context(), `
			select count(*)::int from app.placement_test_attempts
			where student_id = $1 and cleared_at is null
			  and (
			    status = 'expired'
			    or (status = 'in_progress' and expires_at is not null and expires_at + interval '30 seconds' < now())
			  )`, p.AccountID).Scan(&expiredCount); err != nil {
			return err
		}
		if out.ActiveAttemptID == nil && expiredCount > 0 {
			if expiredCount >= maxExpiredPlacementAttempts {
				out.RetakeBlocked = true
				out.Available = false
			}
			var (
				expID     string
				expAnsRaw []byte
				expQRaw   []byte
			)
			err = m.d.DB.QueryRow(r.Context(), `
				select pta.id, pta.answers, ptv.questions
				from app.placement_test_attempts pta
				join app.placement_test_versions ptv on ptv.id = pta.version_id
				where pta.student_id = $1 and pta.cleared_at is null
				  and (
				    pta.status = 'expired'
				    or (pta.status = 'in_progress' and pta.expires_at is not null and pta.expires_at + interval '30 seconds' < now())
				  )
				order by pta.started_at desc
				limit 1`, p.AccountID).Scan(&expID, &expAnsRaw, &expQRaw)
			if err == nil {
				var expAns map[string]string
				if len(expAnsRaw) > 0 {
					_ = json.Unmarshal(expAnsRaw, &expAns)
				}
				var expQs []PlacementTestQuestion
				if len(expQRaw) > 0 {
					_ = json.Unmarshal(expQRaw, &expQs)
				}
				answered := 0
				for _, v := range expAns {
					if strings.TrimSpace(v) != "" {
						answered++
					}
				}
				out.ExpiredAttempt = &PlacementTestExpiredAttempt{
					AttemptID:     expID,
					AnsweredCount: answered,
					QuestionCount: len(expQs),
					CanRetake:     !out.RetakeBlocked,
				}
			} else if !db.IsNoRows(err) {
				return err
			}
		}
	}

	var latest PlacementTestResult
	err = m.d.DB.QueryRow(r.Context(), `
		select pta.id, pta.score, pta.max_score,
		       pta.placed_course_id, pc.level_code, pc.title, pta.submitted_at
		from app.placement_test_attempts pta
		join app.courses pc on pc.id = pta.placed_course_id
		where pta.student_id = $1 and pta.status = 'submitted'
		  and pta.score is not null and pta.placed_course_id is not null and pta.submitted_at is not null
		order by pta.submitted_at desc
		limit 1`, p.AccountID).
		Scan(&latest.AttemptID, &latest.Score, &latest.MaxScore,
			&latest.PlacedCourseID, &latest.PlacedLevelCode, &latest.PlacedCourseTitle, &latest.SubmittedAt)
	if err == nil {
		out.LatestResult = &latest
	} else if !db.IsNoRows(err) {
		return err
	}

	return httpx.OK(w, out)
}

func (m *Module) finalizeAttemptTx(
	ctx context.Context,
	tx pgx.Tx,
	studentID string,
	attemptID string,
	questions []PlacementTestQuestion,
	bands []PlacementTestBand,
	maxScore int,
	answers map[string]string,
) (PlacementTestResult, error) {
	score := scoreAttempt(questions, answers)
	course, err := resolveBandCourseID(ctx, tx, bands, score)
	if err != nil {
		return PlacementTestResult{}, err
	}
	answersJSON, err := json.Marshal(answers)
	if err != nil {
		return PlacementTestResult{}, err
	}
	var submittedAt time.Time
	if err := tx.QueryRow(ctx, `
		update app.placement_test_attempts
		set status = 'submitted',
		    answers = $2,
		    score = $3,
		    placed_course_id = $4,
		    submitted_at = now(),
		    updated_at = now()
		where id = $1
		returning submitted_at`, attemptID, answersJSON, score, course.ID).Scan(&submittedAt); err != nil {
		return PlacementTestResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		update app.placement_assessments
		set status = 'cancelled', updated_at = now()
		where student_id = $1 and status in ('requested', 'scheduled')`, studentID); err != nil {
		return PlacementTestResult{}, err
	}
	note := fmt.Sprintf("Автомат тест · %d/%d оноо", score, maxScore)
	if _, err := tx.Exec(ctx, `
		insert into app.placement_assessments
			(student_id, format, status, method, attempt_id, placed_course_id, evaluated_at, note)
		values ($1, 'online', 'completed', 'auto_test', $2, $3, now(), $4)`,
		studentID, attemptID, course.ID, note); err != nil {
		return PlacementTestResult{}, err
	}
	if _, err := tx.Exec(ctx, `
		update app.students
		set eligible_course_id = $2,
		    eligibility_source = 'assessment',
		    eligibility_updated_at = now()
		where account_id = $1`, studentID, course.ID); err != nil {
		return PlacementTestResult{}, err
	}
	if err := ensureAcademyProgramTx(ctx, tx, studentID); err != nil {
		return PlacementTestResult{}, err
	}
	return PlacementTestResult{
		AttemptID:         attemptID,
		Score:             score,
		MaxScore:          maxScore,
		PlacedCourseID:    course.ID,
		PlacedLevelCode:   course.LevelCode,
		PlacedCourseTitle: course.Title,
		SubmittedAt:       submittedAt,
	}, nil
}

func (m *Module) lockEligibleForPlacement(ctx context.Context, tx pgx.Tx, studentID string) error {
	var (
		trainingStatus    string
		eligibleCourseID  *string
		eligibilitySource *string
	)
	err := tx.QueryRow(ctx, `
		select s.training_status, ec.id, s.eligibility_source
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		for update of s`, studentID).Scan(&trainingStatus, &eligibleCourseID, &eligibilitySource)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile before taking the placement test")
	}
	if err != nil {
		return err
	}
	if trainingStatus == "withdrawn" {
		return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot take placement tests")
	}
	var inAcademy bool
	if err := tx.QueryRow(ctx, `
		select exists (select 1 from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active')`,
		studentID).Scan(&inAcademy); err != nil {
		return err
	}
	if !inAcademy {
		return httpx.NewError(http.StatusForbidden, "program_not_enrolled", "student is not enrolled in the training program")
	}
	if eligibleCourseID != nil {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set")
	}
	if settled, err := placementSettled(ctx, tx, studentID, eligibilitySource); err != nil {
		return err
	} else if settled {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set by your class")
	}
	return nil
}

func (m *Module) startPlacementTestAttempt(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	if err := m.lockEligibleForPlacement(r.Context(), tx, p.AccountID); err != nil {
		return err
	}

	// Check for an existing in-progress attempt (resume if valid, mark expired without auto-placing if timed out).
	var (
		existingID       string
		existingStatus   string
		existingAnswers  []byte
		existingPlays    []byte
		existingStarted  time.Time
		existingExpires  *time.Time
		existingMaxScore int
		versionNum       int
		versionTitle     string
		versionDesc      string
		versionTimeLimit *int
		versionQuestions []byte
	)
	err = tx.QueryRow(r.Context(), `
		select pta.id, pta.status, pta.answers, pta.audio_plays, pta.started_at, pta.expires_at, pta.max_score,
		       ptv.version, ptv.title, ptv.description, ptv.time_limit_minutes, ptv.questions
		from app.placement_test_attempts pta
		join app.placement_test_versions ptv on ptv.id = pta.version_id
		where pta.student_id = $1 and pta.status = 'in_progress' and pta.cleared_at is null
		for update of pta`, p.AccountID).
		Scan(&existingID, &existingStatus, &existingAnswers, &existingPlays, &existingStarted, &existingExpires, &existingMaxScore,
			&versionNum, &versionTitle, &versionDesc, &versionTimeLimit, &versionQuestions)
	if err == nil {
		var qs []PlacementTestQuestion
		if err := json.Unmarshal(versionQuestions, &qs); err != nil {
			return err
		}
		var saved map[string]string
		if len(existingAnswers) > 0 {
			if err := json.Unmarshal(existingAnswers, &saved); err != nil {
				return err
			}
		}
		if saved == nil {
			saved = map[string]string{}
		}
		if existingExpires != nil && time.Now().After(existingExpires.Add(placementGracePeriod)) {
			if _, err := tx.Exec(r.Context(), `
				update app.placement_test_attempts
				set status = 'expired', updated_at = now()
				where id = $1`, existingID); err != nil {
				return err
			}
			// Continue below to check retake limit and either start a retake or block.
		} else {
			if err := tx.Commit(r.Context()); err != nil {
				return err
			}
			return httpx.OK(w, PlacementTestAttempt{
				ID:               existingID,
				Version:          versionNum,
				Title:            versionTitle,
				Description:      versionDesc,
				TimeLimitMinutes: versionTimeLimit,
				Status:           existingStatus,
				Answers:          saved,
				AudioPlays:       decodeAudioPlays(existingPlays),
				StartedAt:        existingStarted,
				ExpiresAt:        existingExpires,
				ServerTime:       time.Now().UTC(),
				Questions:        m.toStudentQuestions(r.Context(), existingID, qs, versionTimeLimit),
			})
		}
	} else if !db.IsNoRows(err) {
		return err
	}

	var expiredCount int
	if err := tx.QueryRow(r.Context(), `
		select count(*)::int from app.placement_test_attempts
		where student_id = $1 and cleared_at is null and status = 'expired'`, p.AccountID).Scan(&expiredCount); err != nil {
		return err
	}
	if expiredCount >= maxExpiredPlacementAttempts {
		if err := tx.Commit(r.Context()); err != nil {
			return err
		}
		return httpx.NewError(http.StatusConflict, "retake_limit_reached", "retake limit reached; contact training staff")
	}

	var versionID string
	err = tx.QueryRow(r.Context(), `
		select ptv.id, ptv.version, ptv.title, ptv.description, ptv.time_limit_minutes, ptv.questions, ptv.max_score
		from app.placement_tests pt
		join app.placement_test_versions ptv
		  on ptv.test_id = pt.id and ptv.version = pt.published_version
		where pt.slug = $1 and pt.active = true`, placementTestSlug).
		Scan(&versionID, &versionNum, &versionTitle, &versionDesc, &versionTimeLimit, &versionQuestions, &existingMaxScore)
	if db.IsNoRows(err) {
		return httpx.NewError(http.StatusConflict, "test_unavailable", "placement test is not currently available")
	}
	if err != nil {
		return err
	}
	var qs []PlacementTestQuestion
	if err := json.Unmarshal(versionQuestions, &qs); err != nil {
		return err
	}
	if len(qs) == 0 {
		return httpx.NewError(http.StatusConflict, "test_unavailable", "placement test has no questions")
	}

	var expiresAt *time.Time
	now := time.Now().UTC()
	if versionTimeLimit != nil && *versionTimeLimit > 0 {
		e := now.Add(time.Duration(*versionTimeLimit) * time.Minute)
		expiresAt = &e
	}
	var attemptID string
	var startedAt time.Time
	if err := tx.QueryRow(r.Context(), `
		insert into app.placement_test_attempts (student_id, version_id, status, answers, max_score, started_at, expires_at)
		values ($1, $2, 'in_progress', '{}'::jsonb, $3, $4, $5)
		returning id, started_at`, p.AccountID, versionID, existingMaxScore, now, expiresAt).
		Scan(&attemptID, &startedAt); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.JSON(w, http.StatusCreated, PlacementTestAttempt{
		ID:               attemptID,
		Version:          versionNum,
		Title:            versionTitle,
		Description:      versionDesc,
		TimeLimitMinutes: versionTimeLimit,
		Status:           "in_progress",
		Answers:          map[string]string{},
		AudioPlays:       map[string]int{},
		StartedAt:        startedAt,
		ExpiresAt:        expiresAt,
		ServerTime:       now,
		Questions:        m.toStudentQuestions(r.Context(), attemptID, qs, versionTimeLimit),
	})
}

func (m *Module) savePlacementTestAnswers(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	attemptID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Answers    map[string]string `json:"answers"`
		AudioPlays map[string]int    `json:"audioPlays"`
	}
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Lock app.students before app.placement_test_attempts to match lock ordering across training handlers.
	var (
		trainingStatus    string
		eligibleCourseID  *string
		eligibilitySource *string
	)
	if err := tx.QueryRow(r.Context(), `
		select s.training_status, ec.id, s.eligibility_source
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		for update of s`, p.AccountID).Scan(&trainingStatus, &eligibleCourseID, &eligibilitySource); err != nil {
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile first")
		}
		return err
	}

	var (
		status    string
		expiresAt *time.Time
		savedRaw  []byte
		playsRaw  []byte
		qRaw      []byte
	)
	err = tx.QueryRow(r.Context(), `
		select pta.status, pta.expires_at, pta.answers, pta.audio_plays, ptv.questions
		from app.placement_test_attempts pta
		join app.placement_test_versions ptv on ptv.id = pta.version_id
		where pta.id = $1 and pta.student_id = $2
		for update of pta`, attemptID, p.AccountID).
		Scan(&status, &expiresAt, &savedRaw, &playsRaw, &qRaw)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}
	if status != "in_progress" {
		return httpx.NewError(http.StatusConflict, "attempt_closed", "this attempt is already submitted")
	}
	if trainingStatus == "withdrawn" {
		return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot update placement tests")
	}
	var inAcademy bool
	if err := tx.QueryRow(r.Context(), `
		select exists (select 1 from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active')`,
		p.AccountID).Scan(&inAcademy); err != nil {
		return err
	}
	if !inAcademy {
		return httpx.NewError(http.StatusForbidden, "program_not_enrolled", "student is not enrolled in the training program")
	}
	if eligibleCourseID != nil {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set")
	}
	if settled, err := placementSettled(r.Context(), tx, p.AccountID, eligibilitySource); err != nil {
		return err
	} else if settled {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set by your class")
	}
	if expiresAt != nil && time.Now().After(expiresAt.Add(placementGracePeriod)) {
		return httpx.NewError(http.StatusConflict, "attempt_expired", "time limit for this attempt has expired")
	}

	var qs []PlacementTestQuestion
	if err := json.Unmarshal(qRaw, &qs); err != nil {
		return err
	}
	merged := map[string]string{}
	if len(savedRaw) > 0 {
		if err := json.Unmarshal(savedRaw, &merged); err != nil {
			return err
		}
	}
	validated, err := validateAnswersMap(qs, in.Answers)
	if err != nil {
		return err
	}
	for k, v := range validated {
		merged[k] = v
	}
	mergedPlays := decodeAudioPlays(playsRaw)
	validPlays, err := validateAudioPlaysMap(qs, in.AudioPlays)
	if err != nil {
		return err
	}
	for k, v := range validPlays {
		if v > mergedPlays[k] {
			mergedPlays[k] = v
		}
	}
	mergedJSON, err := json.Marshal(merged)
	if err != nil {
		return err
	}
	mergedPlaysJSON, err := json.Marshal(mergedPlays)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `
		update app.placement_test_attempts set answers = $2, audio_plays = $3, updated_at = now() where id = $1`,
		attemptID, mergedJSON, mergedPlaysJSON); err != nil {
		return err
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, map[string]any{"savedCount": len(merged), "audioPlays": mergedPlays})
}

func (m *Module) submitPlacementTestAttempt(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	attemptID, err := parseUUIDParam(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Answers map[string]string `json:"answers"`
	}
	if err := httpx.DecodeOptional(r, &in); err != nil {
		return err
	}

	var recordActivity func(pgx.Tx, string, string, *int, *int) error
	if m.tell != nil {
		recordActivity = m.tell.PrepareTrainingActivity(r.Context(), p.AccountID)
	}

	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	// Always lock student row first to match lock ordering across training handlers.
	var (
		trainingStatus    string
		eligibleCourseID  *string
		eligibilitySource *string
	)
	if err := tx.QueryRow(r.Context(), `
		select s.training_status, ec.id, s.eligibility_source
		from app.students s
		join app.accounts a on a.id = s.account_id
		left join app.courses ec on ec.id = s.eligible_course_id and ec.active = true and ec.deleted_at is null
		where s.account_id = $1 and s.deleted_at is null and a.deleted_at is null
		for update of s`, p.AccountID).Scan(&trainingStatus, &eligibleCourseID, &eligibilitySource); err != nil {
		if db.IsNoRows(err) {
			return httpx.NewError(http.StatusConflict, "profile_required", "complete your student profile first")
		}
		return err
	}

	var (
		status      string
		expiresAt   *time.Time
		clearedAt   *time.Time
		savedRaw    []byte
		score       *int
		maxScore    int
		placedID    *string
		placedCode  *string
		placedTitle *string
		submittedAt *time.Time
		qRaw        []byte
		bRaw        []byte
	)
	err = tx.QueryRow(r.Context(), `
		select pta.status, pta.expires_at, pta.cleared_at, pta.answers, pta.score, pta.max_score,
		       pta.placed_course_id, pc.level_code, pc.title, pta.submitted_at,
		       ptv.questions, ptv.bands
		from app.placement_test_attempts pta
		join app.placement_test_versions ptv on ptv.id = pta.version_id
		left join app.courses pc on pc.id = pta.placed_course_id
		where pta.id = $1 and pta.student_id = $2
		for update of pta`, attemptID, p.AccountID).
		Scan(&status, &expiresAt, &clearedAt, &savedRaw, &score, &maxScore,
			&placedID, &placedCode, &placedTitle, &submittedAt, &qRaw, &bRaw)
	if db.IsNoRows(err) {
		return httpx.ErrNotFound
	}
	if err != nil {
		return err
	}

	// Idempotent replay on network retries.
	if status == "submitted" && score != nil && placedID != nil && placedTitle != nil && submittedAt != nil {
		return httpx.OK(w, PlacementTestResult{
			AttemptID:         attemptID,
			Score:             *score,
			MaxScore:          maxScore,
			PlacedCourseID:    *placedID,
			PlacedLevelCode:   placedCode,
			PlacedCourseTitle: *placedTitle,
			SubmittedAt:       *submittedAt,
		})
	}
	if status != "in_progress" && !(status == "expired" && clearedAt == nil) {
		return httpx.NewError(http.StatusConflict, "attempt_closed", "this attempt cannot be submitted")
	}
	if trainingStatus == "withdrawn" {
		return httpx.NewError(http.StatusConflict, "student_not_active", "withdrawn students cannot submit placement tests")
	}
	var inAcademy bool
	if err := tx.QueryRow(r.Context(), `
		select exists (select 1 from app.student_programs where student_id = $1 and group_id = 'academy' and status = 'active')`,
		p.AccountID).Scan(&inAcademy); err != nil {
		return err
	}
	if !inAcademy {
		return httpx.NewError(http.StatusForbidden, "program_not_enrolled", "student is not enrolled in the training program")
	}
	if eligibleCourseID != nil {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set")
	}
	if settled, err := placementSettled(r.Context(), tx, p.AccountID, eligibilitySource); err != nil {
		return err
	} else if settled {
		return httpx.NewError(http.StatusConflict, "already_placed", "your level is already set by your class")
	}

	var qs []PlacementTestQuestion
	if err := json.Unmarshal(qRaw, &qs); err != nil {
		return err
	}
	var bands []PlacementTestBand
	if err := json.Unmarshal(bRaw, &bands); err != nil {
		return err
	}
	answers := map[string]string{}
	if len(savedRaw) > 0 {
		if err := json.Unmarshal(savedRaw, &answers); err != nil {
			return err
		}
	}
	withinWindow := status == "in_progress" && (expiresAt == nil || !time.Now().After(expiresAt.Add(placementGracePeriod)))
	if withinWindow && len(in.Answers) > 0 {
		validated, err := validateAnswersMap(qs, in.Answers)
		if err != nil {
			return err
		}
		for k, v := range validated {
			answers[k] = v
		}
	}
	if !withinWindow && len(answers) == 0 {
		if status == "in_progress" {
			if _, err := tx.Exec(r.Context(), `
				update app.placement_test_attempts set status = 'expired', updated_at = now() where id = $1`,
				attemptID); err != nil {
				return err
			}
			if err := tx.Commit(r.Context()); err != nil {
				return err
			}
		}
		return httpx.NewError(http.StatusConflict, "attempt_expired_empty", "time expired with no saved answers")
	}

	res, err := m.finalizeAttemptTx(r.Context(), tx, p.AccountID, attemptID, qs, bands, maxScore, answers)
	if err != nil {
		return err
	}
	if recordActivity != nil {
		levelLabel := res.PlacedCourseTitle
		if res.PlacedLevelCode != nil && *res.PlacedLevelCode != "" {
			levelLabel = *res.PlacedLevelCode
		}
		sc := res.Score
		ms := res.MaxScore
		if err := recordActivity(tx, "auto_test", levelLabel, &sc, &ms); err != nil {
			return err
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, res)
}

func (m *Module) selectBeginnerPlacement(w http.ResponseWriter, r *http.Request) error {
	p := auth.MustFrom(r.Context())
	var recordActivity func(pgx.Tx, string, string, *int, *int) error
	if m.tell != nil {
		recordActivity = m.tell.PrepareTrainingActivity(r.Context(), p.AccountID)
	}
	tx, err := m.d.DB.Begin(r.Context())
	if err != nil {
		return err
	}
	defer tx.Rollback(r.Context()) //nolint:errcheck

	if err := m.lockEligibleForPlacement(r.Context(), tx, p.AccountID); err != nil {
		return err
	}

	var preferredID *string
	err = tx.QueryRow(r.Context(), `
		select beginner_course_id from app.placement_tests where slug = $1`, placementTestSlug).Scan(&preferredID)
	if err != nil && !db.IsNoRows(err) {
		return err
	}
	course, err := resolveBeginnerCourse(r.Context(), tx, preferredID)
	if err != nil {
		return err
	}
	if course == nil {
		return httpx.NewError(http.StatusConflict, "test_unavailable", "no active beginner course available")
	}

	if _, err := tx.Exec(r.Context(), `
		update app.placement_assessments
		set status = 'cancelled', updated_at = now()
		where student_id = $1 and status in ('requested', 'scheduled')`, p.AccountID); err != nil {
		return err
	}
	if err := expireOpenPlacementAttemptsTx(r.Context(), tx, p.AccountID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `
		insert into app.placement_assessments
			(student_id, format, status, method, placed_course_id, evaluated_at, note)
		values ($1, 'online', 'completed', 'self_beginner', $2, now(), 'Анхан шатнаас эхлэх сонголт')`,
		p.AccountID, course.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(r.Context(), `
		update app.students
		set eligible_course_id = $2,
		    eligibility_source = 'assessment',
		    eligibility_updated_at = now()
		where account_id = $1`, p.AccountID, course.ID); err != nil {
		return err
	}
	if err := ensureAcademyProgramTx(r.Context(), tx, p.AccountID); err != nil {
		return err
	}
	if recordActivity != nil {
		levelLabel := course.Title
		if course.LevelCode != nil && *course.LevelCode != "" {
			levelLabel = *course.LevelCode
		}
		if err := recordActivity(tx, "self_beginner", levelLabel, nil, nil); err != nil {
			return err
		}
	}
	if err := tx.Commit(r.Context()); err != nil {
		return err
	}
	return httpx.OK(w, BeginnerPlacementResult{
		PlacedCourseID:    course.ID,
		PlacedLevelCode:   course.LevelCode,
		PlacedCourseTitle: course.Title,
	})
}
