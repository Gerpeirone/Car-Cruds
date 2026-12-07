package main

import (
	"context"
	"fmt"
	"strings"
	"time"
)

func (a *audit) expect(scenario, name string, r reply, want ...int) bool {
	ok := !r.transport
	if ok {
		ok = false
		for _, w := range want {
			ok = ok || r.Status == w
		}
	}
	wants := make([]string, len(want))
	for i, w := range want {
		wants[i] = fmt.Sprint(w)
	}
	a.record(scenario, name, ok, strings.Join(wants, "|"), r.summary(), map[string]any{"requestId": r.RequestID})
	return ok
}

func (a *audit) security(ctx context.Context) error {
	const s = "security"
	clientA, err := a.register(ctx, "clientea")
	if err != nil {
		return err
	}
	clientB, err := a.register(ctx, "clienteb")
	if err != nil {
		return err
	}
	employee, err := a.register(ctx, "empleado")
	if err != nil {
		return err
	}
	admin, err := a.register(ctx, "admin")
	if err != nil {
		return err
	}
	a.record(s, "registro_publico_asigna_client", clientA.Role == "client" && clientB.Role == "client", "role=client", clientA.Role, nil)
	if err := a.changeRole(ctx, employee, "employee"); err != nil {
		return err
	}
	a.cleanup = append(a.cleanup, a.demote(employee))
	if err := a.changeRole(ctx, admin, "admin"); err != nil {
		return err
	}
	a.cleanup = append(a.cleanup, a.demote(admin))
	a.info(s, "cuentas_de_prueba", "cuentas registradas por el flujo público; roles employee/admin asignados por la API administrativa y restablecidos a client al finalizar", map[string]any{"clientA": clientA.ID, "clientB": clientB.ID, "employee": employee.ID, "admin": admin.ID})

	// 1. Ausencia de credenciales y credenciales inválidas.
	for _, path := range []string{"/v1/vehicles?page=1&pageSize=1", "/v1/me/reservations", "/v1/reservations", "/v1/admin/accounts", "/v1/customers", "/v1/admin/employees", "/v1/session"} {
		a.expect(s, "sin_credencial GET "+path, a.do(ctx, "GET", path, auth{}, nil, ""), 401)
	}
	a.expect(s, "bearer_inexistente", a.do(ctx, "GET", "/v1/vehicles?page=1&pageSize=1", bearer("audit-invalid-"+strings.Repeat("x", 30)), nil, ""), 401)
	a.expect(s, "esquema_basic", a.do(ctx, "GET", "/v1/vehicles?page=1&pageSize=1", auth{headers: map[string]string{"Authorization": "Basic YWRtaW46YWRtaW4="}}, nil, ""), 401)
	a.expect(s, "jwt_valido_como_bearer_no_admitido", a.do(ctx, "GET", "/v1/me/reservations", bearer(clientA.access), nil, ""), 401)
	a.expect(s, "cookie_basura", a.do(ctx, "GET", "/v1/me/reservations", auth{access: "no-es-un-jwt"}, nil, ""), 401)
	a.expect(s, "auth_me_cookie_basura", a.do(ctx, "GET", "/v1/auth/me", auth{access: "no-es-un-jwt"}, nil, ""), 401)

	// 2. Sesión válida y control positivo de la herramienta de firma.
	me := a.do(ctx, "GET", "/v1/auth/me", clientA.session(), nil, "")
	var profile struct{ ID, Role string }
	_ = me.decode(&profile)
	a.record(s, "auth_me_sesion_valida", me.Status == 200 && profile.ID == clientA.ID && profile.Role == "client", "200 con la cuenta propia", me.summary(), map[string]any{"requestId": me.RequestID})
	now := time.Now().UTC().Truncate(time.Second)
	const iss, aud = "car-cruds/customers", "car-cruds/api"
	if a.seed != nil {
		control := mint(a.seed, clientA.ID, "client", iss, aud, now, now.Add(5*time.Minute))
		positive := a.do(ctx, "GET", "/v1/me/reservations", auth{access: control}, nil, "")
		a.expect(s, "control_positivo_jwt_firmado_localmente", positive, 200)
		if positive.Status == 200 {
			cases := []struct{ name, token string }{
				{"jwt_vencido", mint(a.seed, clientA.ID, "client", iss, aud, now.Add(-20*time.Minute), now.Add(-5*time.Minute))},
				{"jwt_vencido_hace_1s", mint(a.seed, clientA.ID, "client", iss, aud, now.Add(-2*time.Minute), now.Add(-time.Second))},
				{"jwt_emisor_incorrecto", mint(a.seed, clientA.ID, "client", "otro-emisor", aud, now, now.Add(5*time.Minute))},
				{"jwt_audiencia_incorrecta", mint(a.seed, clientA.ID, "client", iss, "otra-api", now, now.Add(5*time.Minute))},
				{"jwt_rol_desconocido_gym", mint(a.seed, clientA.ID, "gym", iss, aud, now, now.Add(5*time.Minute))},
				{"jwt_rol_service", mint(a.seed, clientA.ID, "service", iss, aud, now, now.Add(5*time.Minute))},
				{"jwt_sujeto_no_uuid", mint(a.seed, "cli-001", "client", iss, aud, now, now.Add(5*time.Minute))},
				{"jwt_emitido_en_el_futuro", mint(a.seed, clientA.ID, "client", iss, aud, now.Add(10*time.Minute), now.Add(20*time.Minute))},
			}
			for _, c := range cases {
				a.expect(s, c.name, a.do(ctx, "GET", "/v1/me/reservations", auth{access: c.token}, nil, ""), 401)
			}
		}
	} else {
		a.add(check{Scenario: s, Name: "jwt_fabricados_con_clave_local", Status: "SKIP", Observed: "JWT_SIGNING_SEED no disponible"})
	}
	a.expect(s, "jwt_firmado_con_otra_clave", a.do(ctx, "GET", "/v1/me/reservations", auth{access: mint(randomSeed(), clientA.ID, "client", iss, aud, now, now.Add(5*time.Minute))}, nil, ""), 401)
	a.expect(s, "jwt_alg_none", a.do(ctx, "GET", "/v1/me/reservations", auth{access: unsigned(clientA.access)}, nil, ""), 401)
	a.expect(s, "jwt_rol_alterado_admin_firma_original", a.do(ctx, "GET", "/v1/admin/accounts", auth{access: tamper(clientA.access, "admin")}, nil, ""), 401)
	a.expect(s, "jwt_rol_alterado_en_ruta_propia", a.do(ctx, "GET", "/v1/me/reservations", auth{access: tamper(clientA.access, "admin")}, nil, ""), 401)

	// 3. Encabezados de identidad falsificados no amplían permisos.
	spoof := clientA.session()
	spoof.headers = map[string]string{"X-Role": "admin", "X-User-Id": admin.ID, "X-Customer-Id": clientB.ID, "X-Forwarded-User": admin.ID}
	a.expect(s, "encabezados_identidad_falsificados_admin", a.do(ctx, "GET", "/v1/admin/accounts", spoof, nil, ""), 403)

	// 4. Permisos por rol con sesiones JWT reales.
	a.expect(s, "client_lista_cuentas", a.do(ctx, "GET", "/v1/admin/accounts", clientA.session(), nil, ""), 403)
	a.expect(s, "client_autoasigna_admin", a.do(ctx, "PUT", "/v1/admin/accounts/"+clientA.ID, clientA.session(), map[string]string{"expectedRole": "client", "role": "admin"}, ""), 403)
	a.expect(s, "client_alta_vehiculo", a.do(ctx, "POST", "/v1/vehicles", clientA.session(), map[string]any{"vehicleId": "audit-denied"}, ""), 403)
	a.expect(s, "client_personal_admin", a.do(ctx, "GET", "/v1/admin/employees", clientA.session(), nil, ""), 403)
	a.expect(s, "client_lista_clientes", a.do(ctx, "GET", "/v1/customers", clientA.session(), nil, ""), 403)
	a.expect(s, "client_ficha_cliente_ajeno", a.do(ctx, "GET", "/v1/customers/"+clientB.ID, clientA.session(), nil, ""), 403, 404)
	a.expect(s, "client_alta_cliente", a.do(ctx, "POST", "/v1/customers", clientA.session(), map[string]any{"id": "audit-denied", "name": "x", "active": true}, ""), 403)
	a.expect(s, "client_mantenimiento", a.do(ctx, "POST", "/v1/maintenance", clientA.session(), map[string]any{"vehicleId": "auto-001", "startsOn": day(a.today(), 200), "endsOn": day(a.today(), 201)}, ""), 403)
	a.expect(s, "client_lista_reservas_ajenas", a.do(ctx, "GET", "/v1/reservations?customerId="+clientB.ID, clientA.session(), nil, ""), 403)
	a.expect(s, "employee_lista_cuentas", a.do(ctx, "GET", "/v1/admin/accounts", employee.session(), nil, ""), 403)
	a.expect(s, "employee_cambia_rol", a.do(ctx, "PUT", "/v1/admin/accounts/"+employee.ID, employee.session(), map[string]string{"expectedRole": "employee", "role": "admin"}, ""), 403)
	a.expect(s, "employee_alta_vehiculo", a.do(ctx, "POST", "/v1/vehicles", employee.session(), map[string]any{"vehicleId": "audit-denied"}, ""), 403)
	a.expect(s, "employee_personal_admin", a.do(ctx, "GET", "/v1/admin/employees", employee.session(), nil, ""), 403)
	a.expect(s, "employee_lista_clientes", a.do(ctx, "GET", "/v1/customers", employee.session(), nil, ""), 200)
	a.expect(s, "employee_reservas_de_cliente", a.do(ctx, "GET", "/v1/reservations?customerId="+clientA.ID, employee.session(), nil, ""), 200)
	a.expect(s, "admin_jwt_lista_cuentas", a.do(ctx, "GET", "/v1/admin/accounts", admin.session(), nil, ""), 200)
	a.expect(s, "admin_jwt_personal_admin", a.do(ctx, "GET", "/v1/admin/employees", admin.session(), nil, ""), 200)
	a.expect(s, "gym_reservas", a.do(ctx, "GET", "/v1/reservations?customerId=cli-001", bearer(a.gym), nil, ""), 403)
	a.expect(s, "gym_cuentas", a.do(ctx, "GET", "/v1/admin/accounts", bearer(a.gym), nil, ""), 403)
	a.expect(s, "credencial_client_aplicacion_en_ruta_personal", a.do(ctx, "GET", "/v1/me/reservations", bearer(a.client), nil, ""), 401)
	a.expect(s, "registro_con_rol", a.do(ctx, "POST", "/v1/auth/register", auth{}, map[string]string{"firstName": "Aud", "lastName": "Rol", "email": "audit-role-" + a.run + "@example.test", "dni": "30111222", "phone": "3515550123", "password": "Audit#9aaaaaaa", "passwordConfirmation": "Audit#9aaaaaaa", "role": "admin"}, ""), 400)

	// 5. Ownership de reservas.
	v, err := a.newVehicle(ctx, "AuditSeg"+a.run)
	if err != nil {
		return err
	}
	created := a.do(ctx, "POST", "/v1/me/reservations", clientA.session(), a.booking(v.ID, 30, 2), "audit-own-"+a.run)
	var rA reservation
	if created.Status != 201 || created.decode(&rA) != nil {
		a.expect(s, "reserva_propia_A", created, 201)
		return fmt.Errorf("no se pudo crear la reserva de A")
	}
	a.cleanup = append(a.cleanup, a.release(rA.ID))
	a.record(s, "reserva_propia_A_identidad_del_jwt", rA.CustomerID == clientA.ID, "customerId=cuenta A", rA.CustomerID, map[string]any{"reservationId": rA.ID})
	a.expect(s, "B_consulta_reserva_de_A_ruta_propia", a.do(ctx, "GET", "/v1/me/reservations/"+rA.ID, clientB.session(), nil, ""), 404)
	a.expect(s, "B_cancela_reserva_de_A_ruta_propia", a.do(ctx, "DELETE", "/v1/me/reservations/"+rA.ID, clientB.session(), nil, ""), 404)
	a.expect(s, "B_consulta_reserva_de_A_ruta_operativa", a.do(ctx, "GET", "/v1/reservations/"+rA.ID, clientB.session(), nil, ""), 404)
	a.expect(s, "B_cancela_reserva_de_A_ruta_operativa", a.do(ctx, "DELETE", "/v1/reservations/"+rA.ID, clientB.session(), nil, ""), 404)
	a.expect(s, "B_reserva_a_nombre_de_A_ruta_propia", a.do(ctx, "POST", "/v1/me/reservations", clientB.session(), map[string]any{"vehicleId": v.ID, "customerId": clientA.ID, "startsOn": day(a.today(), 40), "endsOn": day(a.today(), 41), "expectedTotalMinor": rate}, "audit-steal-"+a.run), 403)
	a.expect(s, "B_reserva_a_nombre_de_A_ruta_operativa", a.do(ctx, "POST", "/v1/reservations", clientB.session(), map[string]any{"vehicleId": v.ID, "customerId": clientA.ID, "startsOn": day(a.today(), 42), "endsOn": day(a.today(), 43), "expectedTotalMinor": rate}, "audit-steal2-"+a.run), 403)
	a.expect(s, "B_lista_reservas_de_A_ruta_propia", a.do(ctx, "GET", "/v1/me/reservations?customerId="+clientA.ID, clientB.session(), nil, ""), 403)
	listB := a.do(ctx, "GET", "/v1/me/reservations", clientB.session(), nil, "")
	a.record(s, "B_lista_propia_no_incluye_A", listB.Status == 200 && !strings.Contains(string(listB.body), rA.ID), "200 sin la reserva de A", listB.summary(), nil)
	a.expect(s, "admin_jwt_ruta_personal_reserva_ajena", a.do(ctx, "GET", "/v1/me/reservations/"+rA.ID, admin.session(), nil, ""), 404)
	a.expect(s, "employee_ruta_operativa_reserva_de_A", a.do(ctx, "GET", "/v1/reservations/"+rA.ID, employee.session(), nil, ""), 200)
	a.expect(s, "A_retiro_propio_operacion_administrativa", a.do(ctx, "POST", "/v1/me/reservations/"+rA.ID+"/pickup", clientA.session(), nil, ""), 403)
	a.expect(s, "A_retiro_ruta_operativa", a.do(ctx, "POST", "/v1/reservations/"+rA.ID+"/pickup", clientA.session(), nil, ""), 403)
	a.expect(s, "campo_extra_status_en_reserva", a.do(ctx, "POST", "/v1/me/reservations", clientA.session(), map[string]any{"vehicleId": v.ID, "startsOn": day(a.today(), 50), "endsOn": day(a.today(), 51), "expectedTotalMinor": rate, "status": "COMPLETED"}, "audit-mass-"+a.run), 400)
	after := a.do(ctx, "GET", "/v1/me/reservations/"+rA.ID, clientA.session(), nil, "")
	var stillA reservation
	_ = after.decode(&stillA)
	a.record(s, "reserva_de_A_intacta_tras_intentos_ajenos", after.Status == 200 && stillA.Status == "RESERVED" && stillA.CustomerID == clientA.ID, "200 RESERVED de A", after.summary()+" "+stillA.Status, nil)

	// 6. Protección de origen cruzado con cookies.
	cross := clientA.session()
	cross.headers = map[string]string{"Origin": "https://atacante.example", "Sec-Fetch-Site": "cross-site"}
	a.expect(s, "post_origen_cruzado_con_cookie", a.do(ctx, "POST", "/v1/me/reservations", cross, a.booking(v.ID, 60, 1), "audit-csrf-"+a.run), 403)
	a.expect(s, "delete_origen_cruzado_con_cookie", a.do(ctx, "DELETE", "/v1/me/reservations/"+rA.ID, cross, nil, ""), 403)

	// 7. Rotación y revocación de refresh.
	oldRefresh := clientB.refresh
	refreshed := a.do(ctx, "POST", "/v1/auth/refresh", auth{refresh: oldRefresh, headers: map[string]string{"Content-Type": "application/json"}}, []byte("{}"), "")
	a.expect(s, "refresh_valido", refreshed, 200)
	newRefresh, newAccess := refreshed.cookie(refreshCookie), refreshed.cookie(accessCookie)
	a.record(s, "refresh_rota_credenciales", newRefresh != "" && newRefresh != oldRefresh && newAccess != "", "refresh nuevo distinto y access nuevo", fmt.Sprintf("nuevoRefresh=%t nuevoAccess=%t", newRefresh != "" && newRefresh != oldRefresh, newAccess != ""), nil)
	a.expect(s, "refresh_reutilizado", a.do(ctx, "POST", "/v1/auth/refresh", auth{refresh: oldRefresh}, []byte("{}"), ""), 401)
	a.expect(s, "logout", a.do(ctx, "POST", "/v1/auth/logout", auth{refresh: newRefresh}, []byte("{}"), ""), 204)
	a.expect(s, "refresh_despues_de_logout", a.do(ctx, "POST", "/v1/auth/refresh", auth{refresh: newRefresh}, []byte("{}"), ""), 401)
	afterLogout := a.do(ctx, "GET", "/v1/auth/me", auth{access: newAccess}, nil, "")
	a.info(s, "access_jwt_tras_logout", fmt.Sprintf("GET /v1/auth/me con el access previo: %s (límite documentado: el access vale hasta exp)", afterLogout.summary()), nil)

	// 8. Cambio de rol y JWT emitido previamente.
	previousAdmin := admin.session()
	if err := a.demote(admin)(ctx); err != nil {
		return err
	}
	if admin.Role == "admin" {
		a.add(check{Scenario: s, Name: "jwt_admin_previo_tras_degradar_rol", Status: "SKIP", Observed: "no se degradó: era el único administrador del entorno"})
		return nil
	}
	stale := a.do(ctx, "GET", "/v1/admin/accounts", previousAdmin, nil, "")
	a.info(s, "jwt_admin_previo_tras_degradar_rol", fmt.Sprintf("GET /v1/admin/accounts con el JWT anterior: %s (límite documentado: el rol cambia con el siguiente JWT; TTL configurado)", stale.summary()), nil)
	if err := a.login(ctx, admin); err == nil {
		a.expect(s, "jwt_nuevo_tras_degradar_rol", a.do(ctx, "GET", "/v1/admin/accounts", admin.session(), nil, ""), 403)
	}
	return nil
}
