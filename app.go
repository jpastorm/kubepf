package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/mattn/go-sqlite3"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// =================== MODELO =======================

type App struct {
	ctx          context.Context
	portForwards map[string]*PortForward
	mu           sync.RWMutex
	db           *sql.DB
	namespaces   []string
}

type Pod struct {
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Status    string `json:"status"`
}

type PortForward struct {
	ID          string    `json:"id"`
	Namespace   string    `json:"namespace"`
	PodName     string    `json:"podName"`
	LocalPort   string    `json:"localPort"`
	RemotePort  string    `json:"remotePort"`
	Status      string    `json:"status"`
	StartedAt   time.Time `json:"startedAt"`
	cmd         *exec.Cmd
	stopChannel chan bool
}

type NamespaceGroup struct {
	ID         int         `json:"id"`
	Name       string      `json:"name"`
	Namespaces []string    `json:"namespaces"`
	Pods       []PodConfig `json:"pods"`
	CreatedAt  string      `json:"createdAt"`
}

// Puertos opcionales: si están vacíos, se autocompletan al iniciar PF grupal
type PodConfig struct {
	Namespace  string `json:"namespace"`
	PodName    string `json:"podName"`
	LocalPort  string `json:"localPort,omitempty"`
	RemotePort string `json:"remotePort,omitempty"`
}

// ============== K8s structs mínimos ==============

type k8sPodList struct {
	Items []k8sPod `json:"items"`
}
type k8sPod struct {
	Metadata struct {
		Name string `json:"name"`
	} `json:"metadata"`
	Status struct {
		Phase             string             `json:"phase"`
		ContainerStatuses []k8sContainerStat `json:"containerStatuses"`
	} `json:"status"`
}
type k8sContainerStat struct {
	Ready bool `json:"ready"`
}

// ================ Logging helpers =================

func (a *App) logInfof(format string, v ...interface{}) {
	if a != nil && a.ctx != nil {
		runtime.LogInfof(a.ctx, format, v...)
	} else {
		fmt.Printf("[INFO] "+format+"\n", v...)
	}
}
func (a *App) logWarnf(format string, v ...interface{}) {
	if a != nil && a.ctx != nil {
		runtime.LogWarningf(a.ctx, format, v...)
	} else {
		fmt.Printf("[WARN] "+format+"\n", v...)
	}
}
func (a *App) logErrorf(format string, v ...interface{}) {
	if a != nil && a.ctx != nil {
		runtime.LogErrorf(a.ctx, format, v...)
	} else {
		fmt.Printf("[ERROR] "+format+"\n", v...)
	}
}
func (a *App) logDebugf(format string, v ...interface{}) {
	if a != nil && a.ctx != nil {
		runtime.LogDebugf(a.ctx, format, v...)
	} else {
		fmt.Printf("[DEBUG] "+format+"\n", v...)
	}
}
func (a *App) logDebug(msg string) {
	if a != nil && a.ctx != nil {
		runtime.LogDebug(a.ctx, msg)
	} else {
		fmt.Printf("[DEBUG] %s\n", msg)
	}
}

// ================ Helpers kubectl =================

func ensureKubectl() error {
	if _, err := exec.LookPath("kubectl"); err != nil {
		return errors.New("no se encontró 'kubectl' en PATH")
	}
	return nil
}

func runKubectl(ctx context.Context, args ...string) ([]byte, error) {
	if err := ensureKubectl(); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "kubectl", args...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return nil, fmt.Errorf("kubectl %v: %s", args, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("kubectl %v: %w", args, err)
	}
	return out, nil
}

func podDisplayStatus(p k8sPod) string {
	phase := strings.TrimSpace(p.Status.Phase)
	if phase == "" {
		return "Unknown"
	}
	allReady := true
	for _, cs := range p.Status.ContainerStatuses {
		if !cs.Ready {
			allReady = false
			break
		}
	}
	if phase == "Running" && !allReady {
		return "NotReady"
	}
	return phase
}

// ================= Ciclo de vida ==================

func NewApp() *App {
	app := &App{
		portForwards: make(map[string]*PortForward),
		namespaces:   []string{"qa-fifmx"},
	}
	_ = app.initDB()
	if ns, err := app.GetNamespaces(); err == nil && len(ns) > 0 {
		app.mu.Lock()
		app.namespaces = ns
		app.mu.Unlock()
	}
	return app
}

func (a *App) startup(ctx context.Context) { a.ctx = ctx }

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	for _, pf := range a.portForwards {
		if pf.Status == "running" && pf.stopChannel != nil {
			close(pf.stopChannel)
		}
	}
	a.mu.Unlock()
	if a.db != nil {
		_ = a.db.Close()
	}
}

// ================== DB ============================

func (a *App) initDB() error {
	confDir, err := os.UserConfigDir()
	if err != nil || strings.TrimSpace(confDir) == "" {
		confDir = "."
	}
	appDir := filepath.Join(confDir, "KubePF")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		return fmt.Errorf("mkdir %s: %w", appDir, err)
	}
	dbPath := filepath.Join(appDir, "kubepf.db")

	db, err := sql.Open("sqlite3", dbPath)
	if err != nil {
		return err
	}
	a.db = db

	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS namespaces (
  name TEXT PRIMARY KEY
);`); err != nil {
		return err
	}

	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS namespace_groups (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  name TEXT NOT NULL UNIQUE,
  namespaces TEXT NOT NULL,
  pods TEXT NOT NULL DEFAULT '[]',
  created_at DATETIME DEFAULT CURRENT_TIMESTAMP
);`); err != nil {
		return err
	}

	if _, err := db.Exec(`INSERT OR IGNORE INTO namespaces(name) VALUES (?)`, "qa-fifmx"); err != nil {
		a.logWarnf("seed default ns failed: %v", err)
	}
	a.logInfof("DB ready at %s", dbPath)
	return nil
}

// ==================== Namespaces ==================

func (a *App) GetNamespaces() ([]string, error) {
	if a.db == nil {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return append([]string(nil), a.namespaces...), nil
	}
	rows, err := a.db.Query(`SELECT name FROM namespaces ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		out = []string{"qa-fifmx"}
	}
	a.mu.Lock()
	a.namespaces = out
	a.mu.Unlock()
	return out, nil
}

func (a *App) AddNamespace(namespace string) error {
	ns := strings.TrimSpace(namespace)
	if ns == "" {
		return fmt.Errorf("namespace vacío")
	}
	if a.db == nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		for _, x := range a.namespaces {
			if x == ns {
				return fmt.Errorf("namespace %s ya existe", ns)
			}
		}
		a.namespaces = append(a.namespaces, ns)
		return nil
	}
	_, err := a.db.Exec(`INSERT INTO namespaces(name) VALUES (?)`, ns)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return fmt.Errorf("namespace %s ya existe", ns)
		}
		return err
	}
	return nil
}

func (a *App) RemoveNamespace(namespace string) error {
	ns := strings.TrimSpace(namespace)
	if ns == "" {
		return fmt.Errorf("namespace vacío")
	}
	if ns == "qa-fifmx" {
		return fmt.Errorf("no puedes eliminar el namespace por defecto")
	}
	if a.db == nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		idx := -1
		for i, x := range a.namespaces {
			if x == ns {
				idx = i
				break
			}
		}
		if idx == -1 {
			return fmt.Errorf("namespace %s no encontrado", ns)
		}
		a.namespaces = append(a.namespaces[:idx], a.namespaces[idx+1:]...)
		return nil
	}
	res, err := a.db.Exec(`DELETE FROM namespaces WHERE name = ?`, ns)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("namespace %s no encontrado", ns)
	}
	return nil
}

// ===================== Pods =======================

func (a *App) GetPods(namespace string) ([]Pod, error) {
	nsList, err := a.GetNamespaces()
	if err != nil {
		return nil, err
	}
	found := false
	for _, ns := range nsList {
		if ns == namespace {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("namespace %s not found", namespace)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()

	out, err := runKubectl(ctx, "-n", namespace, "get", "pods", "-o", "json")
	if err != nil {
		return nil, err
	}

	var list k8sPodList
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("parse pods json: %w", err)
	}

	pods := make([]Pod, 0, len(list.Items))
	for _, it := range list.Items {
		pods = append(pods, Pod{
			Name: it.Metadata.Name, Namespace: namespace, Status: podDisplayStatus(it),
		})
	}
	return pods, nil
}

func (a *App) SearchPods(namespace, query string) ([]Pod, error) {
	a.logDebugf("[SearchPods] ns=%s q=%s", namespace, query)
	pods, err := a.GetPods(namespace)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(query) == "" {
		return pods, nil
	}
	q := strings.ToLower(query)
	out := make([]Pod, 0, len(pods))
	for _, p := range pods {
		if strings.Contains(strings.ToLower(p.Name), q) {
			out = append(out, p)
		}
	}
	a.logInfof("[SearchPods] matched=%d", len(out))
	return out, nil
}

// ================== Port-forward ==================

func (a *App) StartPortForward(namespace, podName, localPort, remotePort string) (*PortForward, error) {
	if err := ensureKubectl(); err != nil {
		return nil, err
	}
	a.logDebugf("[StartPortForward] %s/%s %s:%s", namespace, podName, localPort, remotePort)

	id := fmt.Sprintf("%s-%s-%s", namespace, podName, localPort)

	a.mu.Lock()
	if _, exists := a.portForwards[id]; exists {
		a.mu.Unlock()
		return nil, fmt.Errorf("puerto %s ya está en uso", localPort)
	}
	pf := &PortForward{
		ID: id, Namespace: namespace, PodName: podName,
		LocalPort: localPort, RemotePort: remotePort,
		Status: "starting", StartedAt: time.Now(), stopChannel: make(chan bool),
	}
	a.portForwards[id] = pf
	a.mu.Unlock()

	go a.runPortForward(pf)
	return pf, nil
}

func (a *App) runPortForward(pf *PortForward) {
	cmd := exec.Command("kubectl", "-n", pf.Namespace, "port-forward", pf.PodName, fmt.Sprintf("%s:%s", pf.LocalPort, pf.RemotePort))
	pf.cmd = cmd
	if err := cmd.Start(); err != nil {
		a.mu.Lock()
		pf.Status = "failed"
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	pf.Status = "running"
	a.mu.Unlock()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case <-pf.stopChannel:
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		a.mu.Lock()
		pf.Status = "stopped"
		a.mu.Unlock()
	case err := <-done:
		a.mu.Lock()
		if err != nil {
			pf.Status = "failed"
		} else {
			pf.Status = "stopped"
		}
		a.mu.Unlock()
	}
}

func (a *App) StopPortForward(id string) error {
	a.mu.Lock()
	pf, ok := a.portForwards[id]
	if !ok {
		a.mu.Unlock()
		return fmt.Errorf("port forward not found")
	}
	if pf.Status == "running" && pf.stopChannel != nil {
		close(pf.stopChannel)
	}
	delete(a.portForwards, id)
	a.mu.Unlock()
	return nil
}

func (a *App) GetPortForwards() []PortForward {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]PortForward, 0, len(a.portForwards))
	for _, pf := range a.portForwards {
		out = append(out, PortForward{
			ID: pf.ID, Namespace: pf.Namespace, PodName: pf.PodName,
			LocalPort: pf.LocalPort, RemotePort: pf.RemotePort,
			Status: pf.Status, StartedAt: pf.StartedAt,
		})
	}
	return out
}

func (a *App) StopAllPortForwards() error {
	a.logDebug("[StopAllPortForwards]")
	a.mu.Lock()
	defer a.mu.Unlock()
	for id, pf := range a.portForwards {
		if pf.Status == "running" && pf.stopChannel != nil {
			close(pf.stopChannel)
		}
		delete(a.portForwards, id)
	}
	return nil
}

// =================== Grupos =======================

func (a *App) CreateNamespaceGroup(name string, namespaces []string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized (initDB no se completó)")
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("el nombre es requerido")
	}
	if len(namespaces) == 0 {
		return fmt.Errorf("debes seleccionar al menos un namespace")
	}

	nsJSON, _ := json.Marshal(namespaces)
	_, err := a.db.Exec(`INSERT INTO namespace_groups (name, namespaces, pods) VALUES (?, ?, '[]')`, name, string(nsJSON))
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "unique") {
			return fmt.Errorf("ya existe un grupo con el nombre %q", name)
		}
		return fmt.Errorf("error creating group: %w", err)
	}
	return nil
}

func (a *App) GetNamespaceGroups() ([]NamespaceGroup, error) {
	if a.db == nil {
		return nil, fmt.Errorf("database not initialized (initDB no se completó)")
	}
	rows, err := a.db.Query(`SELECT id, name, namespaces, pods, created_at FROM namespace_groups ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("error querying namespace groups: %v", err)
	}
	defer rows.Close()

	var groups []NamespaceGroup
	for rows.Next() {
		var g NamespaceGroup
		var nsJSON, podsJSON string
		if err := rows.Scan(&g.ID, &g.Name, &nsJSON, &podsJSON, &g.CreatedAt); err != nil {
			return nil, fmt.Errorf("error scanning row: %v", err)
		}
		if err := json.Unmarshal([]byte(nsJSON), &g.Namespaces); err != nil || g.Namespaces == nil {
			g.Namespaces = []string{}
		}
		if podsJSON == "" {
			podsJSON = "[]"
		}
		if err := json.Unmarshal([]byte(podsJSON), &g.Pods); err != nil || g.Pods == nil {
			g.Pods = []PodConfig{}
		}
		groups = append(groups, g)
	}
	return groups, nil
}

func (a *App) UpdateNamespaceGroup(id int, name string, namespaces []string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized (initDB no se completó)")
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("el nombre es requerido")
	}
	if len(namespaces) == 0 {
		return fmt.Errorf("debes seleccionar al menos un namespace")
	}

	nsJSON, _ := json.Marshal(namespaces)
	_, err := a.db.Exec(`UPDATE namespace_groups SET name = ?, namespaces = ? WHERE id = ?`, name, string(nsJSON), id)
	if err != nil {
		low := strings.ToLower(err.Error())
		if strings.Contains(low, "unique") {
			return fmt.Errorf("ya existe un grupo con el nombre %q", name)
		}
		return fmt.Errorf("error updating pod group: %v", err)
	}
	return nil
}

func (a *App) DeleteNamespaceGroup(id int) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized (initDB no se completó)")
	}
	_, err := a.db.Exec(`DELETE FROM namespace_groups WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("error deleting namespace group: %v", err)
	}
	return nil
}

// ------ CRUD de Pods en un grupo -----------

func (a *App) AddPodToGroup(groupID int, pod PodConfig) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}
	pod.Namespace = strings.TrimSpace(pod.Namespace)
	pod.PodName = strings.TrimSpace(pod.PodName)
	pod.LocalPort = strings.TrimSpace(pod.LocalPort)
	pod.RemotePort = strings.TrimSpace(pod.RemotePort)

	if pod.Namespace == "" || pod.PodName == "" {
		return fmt.Errorf("namespace y podName son requeridos")
	}
	// Si llegan puertos, validar numérico
	if pod.LocalPort != "" {
		if _, err := strconv.Atoi(pod.LocalPort); err != nil {
			return fmt.Errorf("localPort debe ser numérico si se envía")
		}
	}
	if pod.RemotePort != "" {
		if _, err := strconv.Atoi(pod.RemotePort); err != nil {
			return fmt.Errorf("remotePort debe ser numérico si se envía")
		}
	}

	var podsJSON string
	if err := a.db.QueryRow(`SELECT pods FROM namespace_groups WHERE id = ?`, groupID).Scan(&podsJSON); err != nil {
		return fmt.Errorf("grupo no encontrado: %w", err)
	}
	if podsJSON == "" {
		podsJSON = "[]"
	}
	var pods []PodConfig
	if err := json.Unmarshal([]byte(podsJSON), &pods); err != nil {
		return fmt.Errorf("error parseando pods: %w", err)
	}

	for _, p := range pods {
		if p.Namespace == pod.Namespace && p.PodName == pod.PodName {
			// Si alguno no tiene puertos definidos, considero duplicado para evitar ambigüedad
			if p.LocalPort == "" || p.RemotePort == "" || pod.LocalPort == "" || pod.RemotePort == "" {
				return fmt.Errorf("ese pod ya existe en el grupo")
			}
			if p.LocalPort == pod.LocalPort && p.RemotePort == pod.RemotePort {
				return fmt.Errorf("ese pod ya existe en el grupo con esos puertos")
			}
		}
	}

	pods = append(pods, pod)
	newJSON, _ := json.Marshal(pods)
	_, err := a.db.Exec(`UPDATE namespace_groups SET pods = ? WHERE id = ?`, string(newJSON), groupID)
	return err
}

func (a *App) RemovePodFromGroup(groupID int, namespace, podName, localPort, remotePort string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}
	var podsJSON string
	if err := a.db.QueryRow(`SELECT pods FROM namespace_groups WHERE id = ?`, groupID).Scan(&podsJSON); err != nil {
		return fmt.Errorf("grupo no encontrado: %w", err)
	}
	if podsJSON == "" {
		podsJSON = "[]"
	}
	var pods []PodConfig
	if err := json.Unmarshal([]byte(podsJSON), &pods); err != nil {
		return fmt.Errorf("error parseando pods: %w", err)
	}
	out := make([]PodConfig, 0, len(pods))
	for _, p := range pods {
		if !(p.Namespace == namespace && p.PodName == podName && p.LocalPort == localPort && p.RemotePort == remotePort) {
			out = append(out, p)
		}
	}
	newJSON, _ := json.Marshal(out)
	_, err := a.db.Exec(`UPDATE namespace_groups SET pods = ? WHERE id = ?`, string(newJSON), groupID)
	return err
}

// NUEVO: actualizar puertos de un pod dentro del grupo (persistente)
func (a *App) UpdateGroupPodPorts(groupID int, namespace, podName, newLocal, newRemote string) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}
	newLocal = strings.TrimSpace(newLocal)
	newRemote = strings.TrimSpace(newRemote)
	if newLocal == "" || newRemote == "" {
		return fmt.Errorf("local y remoto son requeridos")
	}
	if _, err := strconv.Atoi(newLocal); err != nil {
		return fmt.Errorf("localPort inválido")
	}
	if _, err := strconv.Atoi(newRemote); err != nil {
		return fmt.Errorf("remotePort inválido")
	}

	var podsJSON string
	if err := a.db.QueryRow(`SELECT pods FROM namespace_groups WHERE id = ?`, groupID).Scan(&podsJSON); err != nil {
		return fmt.Errorf("grupo no encontrado: %w", err)
	}
	if podsJSON == "" {
		podsJSON = "[]"
	}
	var pods []PodConfig
	if err := json.Unmarshal([]byte(podsJSON), &pods); err != nil {
		return fmt.Errorf("error parseando pods: %w", err)
	}

	changed := false
	for i := range pods {
		if pods[i].Namespace == namespace && pods[i].PodName == podName {
			pods[i].LocalPort = newLocal
			pods[i].RemotePort = newRemote
			changed = true
		}
	}
	if !changed {
		return fmt.Errorf("pod no encontrado en el grupo")
	}

	newJSON, _ := json.Marshal(pods)
	_, err := a.db.Exec(`UPDATE namespace_groups SET pods = ? WHERE id = ?`, string(newJSON), groupID)
	return err
}

func (a *App) ClearGroupPods(groupID int) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized")
	}
	_, err := a.db.Exec(`UPDATE namespace_groups SET pods = '[]' WHERE id = ?`, groupID)
	return err
}

// ---- Helpers de puertos -----

// Prioriza 8081..8085, luego otros puertos típicos, luego busca libre
func (a *App) pickFreeLocalPort(used map[int]bool, suggested int) int {
	pri := []int{8081, 8082, 8083, 8084, 8085}
	for _, p := range pri {
		if !used[p] {
			return p
		}
	}
	if suggested > 0 && suggested <= 65535 && !used[suggested] {
		return suggested
	}
	for _, c := range []int{3000, 4200, 5173, 5174, 8000, 8001, 8080, 8086, 8087, 9000, 9001, 49152, 5175, 5500, 7000, 7777, 8888, 10080} {
		if !used[c] {
			return c
		}
	}
	for p := 20000; p <= 65535; p++ {
		if !used[p] {
			return p
		}
	}
	return 8081
}

// ---- Start PF para todos los pods del grupo -----

func (a *App) StartGroupPortForwards(groupID int) error {
	if a.db == nil {
		return fmt.Errorf("database not initialized (initDB no se completó)")
	}

	var podsJSON string
	if err := a.db.QueryRow(`SELECT pods FROM namespace_groups WHERE id = ?`, groupID).Scan(&podsJSON); err != nil {
		return fmt.Errorf("error getting group: %v", err)
	}
	if podsJSON == "" {
		podsJSON = "[]"
	}
	var pods []PodConfig
	if err := json.Unmarshal([]byte(podsJSON), &pods); err != nil {
		return fmt.Errorf("error unmarshaling pods: %v", err)
	}

	_ = a.StopAllPortForwards()

	used := map[int]bool{}
	a.mu.RLock()
	for _, pf := range a.portForwards {
		if lp, err := strconv.Atoi(pf.LocalPort); err == nil {
			used[lp] = true
		}
	}
	a.mu.RUnlock()

	okCount := 0
	for _, p := range pods {
		ns := strings.TrimSpace(p.Namespace)
		name := strings.TrimSpace(p.PodName)

		rp := strings.TrimSpace(p.RemotePort)
		if rp == "" {
			rp = "8080"
		}
		rpNum, _ := strconv.Atoi(rp)
		if rpNum <= 0 || rpNum > 65535 {
			rpNum = 8080
			rp = "8080"
		}

		lp := strings.TrimSpace(p.LocalPort)
		if lp == "" {
			free := a.pickFreeLocalPort(used, rpNum+1)
			lp = strconv.Itoa(free)
		}
		lpNum, err := strconv.Atoi(lp)
		if err != nil || lpNum <= 0 || lpNum > 65535 {
			free := a.pickFreeLocalPort(used, rpNum+1)
			lp = strconv.Itoa(free)
			lpNum = free
		}
		used[lpNum] = true

		if _, err := a.StartPortForward(ns, name, lp, rp); err == nil {
			okCount++
		} else {
			a.logErrorf("[PF fail] %s/%s: %v", ns, name, err)
		}
	}
	a.logInfof("Started %d/%d port-forwards", okCount, len(pods))
	return nil
}

// ==================== Extra: Ping ==================

func (a *App) Ping() string { return "pong" }
