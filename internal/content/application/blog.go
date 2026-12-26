package application

import (
	"context"
	"github.com/HappyLadySauceM/Knowledge-Core/internal/content/domain"
	"github.com/HappyLadySauceM/Knowledge-Core/pkg/security/cryptoutil"
	"strings"
	"time"
	"unicode/utf8"
)

type TermAction uint8

const (
	CreateTerm TermAction = iota + 1
	UpdateTerm
	DeleteTerm
)

type Term struct {
	Color    string `json:"color"`
	Icon     string `json:"icon"`
	Priority int    `json:"priority"`
	Kind     string `json:"kind"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
}
type Comment struct {
	AuthorID  string    `json:"-"`
	Title     string    `json:"title,omitempty"`
	ID        string    `json:"id"`
	ArticleID string    `json:"article_id"`
	Nickname  string    `json:"nickname"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	Reply     string    `json:"reply"`
	CreatedAt time.Time `json:"created_at"`
}
type BlogRepository interface {
	FriendLinks(context.Context, string) ([]FriendLink, error)
	CreateFriend(context.Context, FriendLink) error
	UpdateFriend(context.Context, FriendLink) error
	DeleteFriend(context.Context, string, int64) error
	Friend(context.Context, string) (FriendLink, error)
	Terms(context.Context) ([]Term, error)
	SaveTerm(context.Context, Term, TermAction) error
	Comments(context.Context, string, int) ([]Comment, error)
	AddComment(context.Context, string, Comment) error
	Moderate(context.Context, string, string, string) error
}

func (s *Service) Terms(ctx context.Context) ([]Term, error) { return s.public.Terms(ctx) }
func (s *Service) SaveTerm(ctx context.Context, v Term, action TermAction) error {
	if action != CreateTerm && action != UpdateTerm && action != DeleteTerm {
		return ErrInvalid
	}
	v.Name = strings.TrimSpace(v.Name)
	if !domain.ValidTermStyle(v.Color, v.Icon, v.Priority) {
		return ErrInvalid
	}
	if (v.Kind != "tags" && v.Kind != "categories") || !domain.TermSlug(v.Slug) || (action != DeleteTerm && (v.Name == "" || utf8.RuneCountInString(v.Name) > 40)) {
		return ErrInvalid
	}
	return s.public.SaveTerm(ctx, v, action)
}
func (s *Service) Comments(ctx context.Context, slug string, offset int) ([]Comment, error) {
	if offset < 0 {
		return nil, ErrInvalid
	}
	return s.public.Comments(ctx, slug, offset)
}
func (s *Service) Submit(ctx context.Context, slug, name, body string) error {
	return s.SubmitComment(ctx, slug, "", name, body)
}
func (s *Service) SubmitComment(ctx context.Context, slug, authorID, name, body string) error {
	name = strings.TrimSpace(name)
	body = strings.TrimSpace(body)
	if name == "" || body == "" || utf8.RuneCountInString(name) > 32 || utf8.RuneCountInString(body) > 2000 || strings.ContainsAny(name, "\r\n") {
		return ErrInvalid
	}
	id, err := cryptoutil.NewID()
	if err != nil {
		return err
	}
	return s.public.AddComment(ctx, slug, Comment{ID: id, AuthorID: authorID, Nickname: name, Body: body, Status: "pending", CreatedAt: time.Now().UTC()})
}
func (s *Service) Moderate(ctx context.Context, id, status, reply string) error {
	if !domain.ValidArticleID(id) || (status != "approved" && status != "rejected" && status != "delete") || utf8.RuneCountInString(reply) > 2000 {
		return ErrInvalid
	}
	return s.public.Moderate(ctx, id, status, strings.TrimSpace(reply))
}

type Dashboard struct {
	PendingLinks int64          `json:"pending_links"`
	Published    int64          `json:"published"`
	Drafts       int64          `json:"drafts"`
	Pending      int64          `json:"pending"`
	Media        int64          `json:"media"`
	Trend        map[string]int `json:"trend"`
	Categories   map[string]int `json:"categories"`
	Tags         map[string]int `json:"tags"`
}

func (s *Service) Dashboard(ctx context.Context, org string) (Dashboard, error) {
	return s.public.Overview(ctx, org)
}
func (s *Service) CommentPage(ctx context.Context, org, status string, offset, limit int) ([]Comment, int64, error) {
	if status != "" && status != "approved" && status != "rejected" && status != "pending" {
		return nil, 0, ErrInvalid
	}
	return s.public.CommentPage(ctx, org, status, offset, limit)
}
func (s *Service) ArticlePage(ctx context.Context, in ArticleQuery) (rows []ArticleView, n int64, err error) {
	if in.Status != "" && in.Status != "draft" && in.Status != "published" && in.Status != "changed" || len(in.Search) > 400 {
		return nil, 0, ErrInvalid
	}
	err = s.work.Within(ctx, func(tx Transaction) error {
		role, e := membership(ctx, tx, in.OrganizationID, in.ActorID)
		if e != nil {
			return e
		}
		if role != "owner" {
			return ErrForbidden
		}
		in.Role = role
		n, e = tx.Articles.CountArticles(ctx, in)
		if e != nil {
			return e
		}
		rows, e = tx.Articles.List(ctx, in)
		return e
	})
	return
}
func (s *Service) Browse(ctx context.Context, in ArticleQuery, featured bool, exclude string) ([]ArticleView, error) {
	maximum := 100
	if in.Directory {
		maximum = 1000
	}
	if in.Limit < 1 || in.Limit > maximum || in.Offset < 0 || len(in.Search) > 400 {
		return nil, ErrInvalid
	}
	return s.public.Browse(ctx, in, featured, exclude)
}
