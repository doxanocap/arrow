package templates

type Template struct {
	Master   Master   `yaml:"master"`
	Agent    Agent    `yaml:"agent"`
	Telegram Telegram `yaml:"telegram"`
}

// Master is given to each built-in agent when its session is created.
type Master struct {
	InstructionPrompt string `yaml:"instruction_prompt"`
}

// Agent formats a message delivered to an agent session.
// Arguments: type, message ID, sender key, text.
type Agent struct {
	Message string `yaml:"message"`
}

type Telegram struct {
	Request  string `yaml:"request"`
	Status   string `yaml:"status"`
	Response string `yaml:"response"`
}

type source struct {
	Path string `envconfig:"TEMPLATES_PATH" required:"true"`
}
