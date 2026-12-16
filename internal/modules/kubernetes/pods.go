package kubernetes

type containerStatus struct {
	Name         string
	Ready        bool
	RestartCount int
	State        struct {
		Running    *struct{}
		Waiting    *struct{ Reason string }
		Terminated *struct {
			Reason   string
			ExitCode int
		}
	}
}

func (s containerStatus) state() string {
	switch {
	case s.State.Running != nil:
		return "Running"
	case s.State.Waiting != nil:
		if s.State.Waiting.Reason != "" {
			return s.State.Waiting.Reason
		}
		return "Waiting"
	case s.State.Terminated != nil:
		if s.State.Terminated.Reason != "" {
			return s.State.Terminated.Reason
		}
		if s.State.Terminated.ExitCode == 0 {
			return "Completed"
		}
		return "Error"
	default:
		return "Pending"
	}
}

func (p *object) podStatus(row *Row) {
	if row.Status == "" {
		row.Status = "Pending"
	}
	for _, c := range p.Status.ContainerStatuses {
		if c.Ready {
			row.Ready++
		}
		row.Restarts += c.RestartCount
		if c.State.Waiting != nil || c.State.Terminated != nil {
			row.Status = c.state()
		}
	}
	for _, c := range p.Status.InitContainerStatuses {
		row.Restarts += c.RestartCount
		if c.State.Waiting != nil || (c.State.Terminated != nil && c.State.Terminated.ExitCode != 0) {
			row.Status = "Init:" + c.state()
		}
	}
	if p.Status.Reason != "" {
		row.Status = p.Status.Reason
	}
}
