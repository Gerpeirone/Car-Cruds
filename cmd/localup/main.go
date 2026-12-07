// localup prepares and starts the complete local system without deleting data.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
)

func command(ctx context.Context, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func run(ctx context.Context) error {
	project := flag.String("project", "", "nombre de proyecto Compose; por defecto car-cruds")
	var overrides []string
	flag.Func("override", "archivo Compose adicional; se puede repetir", func(path string) error {
		overrides = append(overrides, path)
		return nil
	})
	wait := flag.Int("wait-timeout", 300, "segundos de espera por el conjunto saludable")
	flag.Parse()
	if flag.NArg() != 0 || *wait < 1 {
		return errors.New("argumentos inválidos; consultar -help")
	}
	files := []string{"compose.yaml", "compose.frontend.yaml", "compose.observability.yaml"}
	files = append(files, overrides...)
	for _, path := range append([]string{"go.mod"}, files...) {
		info, err := os.Stat(path)
		if err != nil || info.IsDir() {
			return errors.New("ejecutar desde la raíz del repositorio con todos los archivos Compose disponibles")
		}
	}
	if err := command(ctx, "docker", "compose", "version"); err != nil {
		return err
	}
	if err := command(ctx, "go", "run", "./cmd/devsetup"); err != nil {
		return err
	}
	args := []string{"compose"}
	if *project != "" {
		args = append(args, "--project-name", *project)
	}
	for _, path := range files {
		args = append(args, "-f", path)
	}
	if err := command(ctx, "docker", append(append([]string{}, args...), "config", "--quiet")...); err != nil {
		return errors.New("configuración incompleta; revisar las variables requeridas en .env sin sobrescribir las credenciales existentes")
	}
	up := append(append([]string{}, args...), "up", "-d", "--build", "--wait", "--wait-timeout", fmt.Sprint(*wait))
	if err := command(ctx, "docker", up...); err != nil {
		return err
	}
	fmt.Println()
	fmt.Println("Sistema local iniciado. Se conservan .env y los volúmenes existentes.")
	for _, service := range []struct{ name, port, label string }{
		{"web", "8080", "Frontend"},
		{"gateway", "8080", "API Gateway"},
		{"grafana", "3000", "Grafana"},
		{"prometheus", "9090", "Prometheus"},
		{"jaeger", "16686", "Jaeger"},
	} {
		portArgs := append(append([]string{}, args...), "port", service.name, service.port)
		address, err := exec.CommandContext(ctx, "docker", portArgs...).Output()
		if err != nil {
			return fmt.Errorf("no se pudo consultar el puerto de %s", service.name)
		}
		fmt.Println(service.label + ": http://" + strings.TrimSpace(string(address)))
	}
	fmt.Println("Grafana: usuario admin; contraseña GRAFANA_ADMIN_PASSWORD del .env local.")
	return nil
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "No se completó el arranque:", err)
		os.Exit(1)
	}
}
