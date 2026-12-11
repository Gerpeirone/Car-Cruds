package business

import (
	"context"
	"regexp"
	"strings"
)

type Customer struct {
	ID, Name string
	Version  int64
	Active   bool
}
type Problem struct{ Code, Message string }

func (p *Problem) Error() string { return p.Code + ": " + p.Message }

type Repository interface {
	Get(context.Context, string) (Customer, error)
	List(context.Context, CustomerQuery) ([]Customer, error)
	Update(context.Context, Customer) (Customer, error)
	Create(context.Context, Customer) error
}
type Service struct{ Repo Repository }

var Identifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func (s *Service) Create(ctx context.Context, c Customer) (Customer, error) {
	c.Name = strings.TrimSpace(c.Name)
	if !Identifier.MatchString(c.ID) || len(c.Name) < 1 || len(c.Name) > 200 {
		return Customer{}, &Problem{"INVALID_INPUT", "Identificador y nombre válidos requeridos."}
	}
	if err := s.Repo.Create(ctx, c); err != nil {
		return Customer{}, err
	}
	return c, nil
}
func (s *Service) Get(ctx context.Context, id string) (Customer, error) {
	if !Identifier.MatchString(id) {
		return Customer{}, &Problem{"INVALID_INPUT", "Identificador inválido."}
	}
	return s.Repo.Get(ctx, id)
}

// CustomerQuery filters the profile list. Search matches part of the
// identifier or of the name, ignoring case; ActiveOnly keeps eligible drivers.
type CustomerQuery struct {
	Page       int
	Search     string
	ActiveOnly bool
}

// MaxSearch bounds the search text accepted by List.
const MaxSearch = 100

func (s *Service) List(ctx context.Context, q CustomerQuery) ([]Customer, error) {
	q.Search = strings.TrimSpace(q.Search)
	if q.Page < 1 || q.Page > 10000 {
		return nil, &Problem{"INVALID_INPUT", "Página inválida."}
	}
	if len([]rune(q.Search)) > MaxSearch {
		return nil, &Problem{"INVALID_INPUT", "La búsqueda admite hasta 100 caracteres."}
	}
	return s.Repo.List(ctx, q)
}

func (s *Service) Update(ctx context.Context, c Customer) (Customer, error) {
	c.Name = strings.TrimSpace(c.Name)
	if !Identifier.MatchString(c.ID) || len(c.Name) < 1 || len(c.Name) > 200 || c.Version < 1 {
		return Customer{}, &Problem{"INVALID_INPUT", "Nombre y versión válidos requeridos."}
	}
	return s.Repo.Update(ctx, c)
}
