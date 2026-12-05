package worker

import "github.com/ronishg27/HookForge/internal/delivery"

type Job struct {
	Delivery delivery.Delivery
	release  func()
}

func (j Job) done() {
	if j.release != nil {
		j.release()
	}
}
