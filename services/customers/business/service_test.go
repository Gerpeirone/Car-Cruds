package business

import (
	"context"
	"strings"
	"testing"
)

type recorder struct{ items map[string]Customer }

func (r *recorder) Create(_ context.Context, c Customer) error              { r.items[c.ID] = c; return nil }
func (r *recorder) Get(_ context.Context, id string) (Customer, error)      { return r.items[id], nil }
func (r *recorder) List(context.Context, CustomerQuery) ([]Customer, error) { return nil, nil }
func TestCustomerValidationBeforePersistence(t *testing.T) {
	r := &recorder{items: map[string]Customer{}}
	s := &Service{Repo: r}
	for _, c := range []Customer{{ID: "bad/id", Name: "Cliente"}, {ID: "cli", Name: " "}, {ID: "cli", Name: strings.Repeat("a", 201)}} {
		if _, err := s.Create(context.Background(), c); err == nil {
			t.Fatal("invalid profile accepted")
		}
	}
	if len(r.items) != 0 {
		t.Fatal("invalid profiles reached persistence")
	}
	c, err := s.Create(context.Background(), Customer{ID: "cli", Name: " Cliente ", Active: true})
	if err != nil || c.Name != "Cliente" || !r.items["cli"].Active {
		t.Fatal(c, err)
	}
}

func (r *recorder) Update(_ context.Context, c Customer) (Customer, error) {
	r.items[c.ID] = c
	return c, nil
}
