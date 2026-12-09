package threads

type Controller struct {
	service Service
}

func New(service Service) Controller {
	return Controller{service: service}
}
