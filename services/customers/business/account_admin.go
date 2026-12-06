package business

import "context"

type AccountAdministration interface {
	ListAccounts(context.Context, int) ([]Account, error)
	ChangeRole(context.Context, string, string, string) (Account, error)
}
type AccountAdmin struct{ Store AccountAdministration }

func (s AccountAdmin) List(ctx context.Context, page int) ([]Account, error) {
	if page < 1 || page > 10000 {
		return nil, &Problem{"INVALID_INPUT", "Página inválida."}
	}
	return s.Store.ListAccounts(ctx, page)
}
func (s AccountAdmin) ChangeRole(ctx context.Context, id, expected, role string) (Account, error) {
	valid := func(r string) bool { return r == "admin" || r == "employee" || r == "client" }
	if !Identifier.MatchString(id) || !valid(expected) || !valid(role) {
		return Account{}, &Problem{"INVALID_INPUT", "Cuenta y roles válidos requeridos."}
	}
	return s.Store.ChangeRole(ctx, id, expected, role)
}
