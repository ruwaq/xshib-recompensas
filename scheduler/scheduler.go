// scheduler.go - Implementación del planificador de tareas para el sistema de recompensas
package scheduler

import (
	"fmt"
	"sync"
	"time"

	"github.com/munay/xshib-rewards-system/models"
	"github.com/munay/xshib-rewards-system/stellar"

	"github.com/robfig/cron/v3"
	"github.com/sirupsen/logrus"
)

// Task representa una tarea programada
type Task struct {
	ID       string
	Schedule string
	Action   func()
	NextRun  time.Time
}

// Scheduler maneja la programación y ejecución de tareas
type Scheduler struct {
	cron     *cron.Cron
	entryIDs map[string]cron.EntryID
	specs    map[string]string // Almacena las especificaciones originales
	mutex    sync.RWMutex
}

// Nuevos métodos para control de tareas
func (s *Scheduler) PauseTask(id string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if entryID, exists := s.entryIDs[id]; exists {
		s.cron.Remove(entryID)
		delete(s.entryIDs, id)
	}
}

func (s *Scheduler) ResumeTask(id string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if spec, exists := s.specs[id]; exists {
		entryID, err := s.cron.AddFunc(spec, s.getTaskFunc(id))
		if err == nil {
			s.entryIDs[id] = entryID
		}
	}
}

func (s *Scheduler) StopTask(id string) {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	if entryID, exists := s.entryIDs[id]; exists {
		s.cron.Remove(entryID)
		delete(s.entryIDs, id)
		delete(s.specs, id)
	}
}

func (s *Scheduler) IsTaskRunning(id string) bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	_, exists := s.entryIDs[id]
	return exists
}

// NewScheduler crea una nueva instancia del planificador
func NewScheduler() *Scheduler {
	s := &Scheduler{
		cron:     cron.New(cron.WithSeconds()),
		entryIDs: make(map[string]cron.EntryID),
		mutex:    sync.RWMutex{},
	}

	// Agregar tarea periódica de sincronización con Stellar
	s.AddTask("stellar_sync", "@every 5m", func() {
		payoutsCache := models.NewPayoutsCache()
		err := stellar.SyncWithNetwork(payoutsCache)
		if err != nil {
			logrus.WithError(err).Error("Error al sincronizar con la red Stellar")
		} else {
			logrus.Info("Sincronización con la red Stellar completada exitosamente")
		}
	})

	return s
}

// Start inicia el planificador
func (s *Scheduler) Start() {
	s.cron.Start()
	logrus.Info("Planificador iniciado")
}

// Stop detiene el planificador
func (s *Scheduler) Stop() {
	if s.cron != nil {
		s.cron.Stop()
		logrus.Info("Planificador detenido")
	}
}

// AddTask agrega una nueva tarea al planificador
func (s *Scheduler) AddTask(id string, schedule string, action func()) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Verificar si la tarea ya existe
	if _, exists := s.entryIDs[id]; exists {
		return fmt.Errorf("la tarea %s ya existe", id)
	}

	// Almacenar la especificación original
	if s.specs == nil {
		s.specs = make(map[string]string)
	}
	s.specs[id] = schedule

	// Agregar la tarea al cron
	entryID, err := s.cron.AddFunc(schedule, func() {
		logrus.WithField("task_id", id).Info("Ejecutando tarea programada")
		action()
		logrus.WithField("task_id", id).Info("Tarea programada completada")
	})

	if err != nil {
		return fmt.Errorf("error al agregar tarea %s: %w", id, err)
	}

	// Guardar ID de la entrada
	s.entryIDs[id] = entryID
	logrus.WithFields(logrus.Fields{
		"task_id":  id,
		"schedule": schedule,
	}).Info("Tarea agregada al planificador")

	return nil
}

// RemoveTask elimina una tarea del planificador
func (s *Scheduler) RemoveTask(id string) error {
	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Verificar si la tarea existe
	entryID, exists := s.entryIDs[id]
	if !exists {
		return fmt.Errorf("la tarea %s no existe", id)
	}

	// Eliminar la tarea
	s.cron.Remove(entryID)
	delete(s.entryIDs, id)

	logrus.WithField("task_id", id).Info("Tarea eliminada del planificador")
	return nil
}

// GetTaskIDs devuelve los IDs de todas las tareas programadas
func (s *Scheduler) GetTaskIDs() []string {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	ids := make([]string, 0, len(s.entryIDs))
	for id := range s.entryIDs {
		ids = append(ids, id)
	}
	return ids
}

// GetTaskSchedule devuelve la programación de una tarea específica
func (s *Scheduler) GetTaskSchedule(id string) (string, error) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	entryID, exists := s.entryIDs[id]
	if !exists {
		return "", fmt.Errorf("la tarea %s no existe", id)
	}

	entry := s.cron.Entry(entryID)
	// Devolvemos la próxima ejecución como string legible
	return entry.Schedule.Next(entry.Prev).Format("2006-01-02 15:04:05"), nil
}

// GetTasks devuelve todas las tareas programadas con sus detalles
func (s *Scheduler) GetTasks() []Task {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	tasks := make([]Task, 0, len(s.entryIDs))
	for id, entryID := range s.entryIDs {
		entry := s.cron.Entry(entryID)
		tasks = append(tasks, Task{
			ID:       id,
			Schedule: "(see config)", // No usamos entry.Schedule.String(), mejor mostrar el cron original si es necesario
			NextRun:  entry.Next,
			Action:   nil, // No incluimos la función para evitar problemas de serialización
		})
	}
	return tasks
}

// getTaskFunc recupera la función original de la tarea
func (s *Scheduler) getTaskFunc(id string) func() {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	// Buscar en el registro de tareas sincronizadas
	if _, exists := s.specs[id]; exists {
		return func() {
			logrus.WithField("task_id", id).Info("Ejecutando tarea reanudada")
			// Aquí deberíamos ejecutar la acción original
			// Necesitamos almacenar las funciones originales en el scheduler
		}
	}
	return func() {
		logrus.WithField("task_id", id).Error("Task function not found")
	}
}
