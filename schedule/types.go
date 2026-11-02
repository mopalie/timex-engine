package schedule

const (
	StatusOK        = "ok"
	StatusChooseOne = "choose_one"
	StatusOverflow  = "overflow"

	SourceFixed   = "fixed"
	SourceTask    = "task"
	SourceProtect = "protect"
)

// Input is the P0 solver boundary. JSON tags match testdata fixtures.
type Input struct {
	Date    string       `json:"date"`
	Now     string       `json:"now"`
	TZ      string       `json:"tz"`
	Params  Params       `json:"params"`
	Profile Profile      `json:"profile"`
	Fixed   []FixedEvent `json:"fixed"`
	Tasks   []Task       `json:"tasks"`
}

type Params struct {
	SleepMinHours          int `json:"sleepMinHours"`
	BreakAfterMinutes      int `json:"breakAfterMinutes"`
	LightBreakAfterMinutes int `json:"lightBreakAfterMinutes"`
	BreakMinutes           int `json:"breakMinutes"`
	MaxBlockMinutes        int `json:"maxBlockMinutes"`
	CommuteMinutes         int `json:"commuteMinutes"`
	// MinHoleMinutes: PreferWhole 忽略比这更碎的空档，避免早餐前 15 分钟开新段。
	// 拆段回退时仍可用碎洞，以免永远排不下。0 表示用默认值。
	MinHoleMinutes int `json:"minHoleMinutes"`
}

type Profile struct {
	Wake           string `json:"wake"`
	Sleep          string `json:"sleep"`
	Meals          []Meal `json:"meals"`
	Peaks          []Peak `json:"peaks"`
	MinFreeMinutes int    `json:"minFreeMinutes"`
	Sport          *Sport `json:"sport"`
}

type Meal struct {
	ID    string `json:"id"`
	Start string `json:"start"`
	End   string `json:"end"`
}

type Peak struct {
	Start string `json:"start"`
	End   string `json:"end"`
	Score int    `json:"score"`
}

type Sport struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type FixedEvent struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Start       string `json:"start"`
	DurationMin int    `json:"durationMin"`
	NeedCommute bool   `json:"needCommute"`
}

type Task struct {
	ID               string  `json:"id"`
	Name             string  `json:"name"`
	DurationMin      int     `json:"durationMin"`
	Deadline         *string `json:"deadline"`
	Importance       string  `json:"importance"`
	Category         string  `json:"category"`
	Intensity        string  `json:"intensity"`
	Locked           bool    `json:"locked"`
	ExplicitDeadline bool    `json:"explicitDeadline"`
	// PreferStart/PreferEnd：半开软窗 [PreferStart, PreferEnd)；缺省则不限。
	PreferStart string `json:"preferStart,omitempty"`
	PreferEnd   string `json:"preferEnd,omitempty"`
}

type Result struct {
	Status     string   `json:"status"`
	Items      []Item   `json:"items"`
	GapMinutes int      `json:"gapMinutes"`
	Conflicts  []string `json:"conflicts"`
}

type Item struct {
	Source        string   `json:"source"`
	RefID         string   `json:"refId"`
	Start         string   `json:"start"`
	End           string   `json:"end"`
	BlockIndex    int      `json:"blockIndex"`
	BlockCount    int      `json:"blockCount"`
	ReasonTag     string   `json:"reasonTag"`
	ConstraintIDs []string `json:"constraintIDs"`
}

// defaultParams is the only place spec-suggested thresholds live.
// Solve reads Params after merge; missing (zero) fields take these values.
func defaultParams() Params {
	return Params{
		SleepMinHours:          6,
		BreakAfterMinutes:      120,
		LightBreakAfterMinutes: 180,
		BreakMinutes:           15,
		MaxBlockMinutes:        120,
		CommuteMinutes:         30,
		MinHoleMinutes:         20,
	}
}

func applyParamDefaults(p Params) Params {
	d := defaultParams()
	if p.SleepMinHours == 0 {
		p.SleepMinHours = d.SleepMinHours
	}
	if p.BreakAfterMinutes == 0 {
		p.BreakAfterMinutes = d.BreakAfterMinutes
	}
	if p.LightBreakAfterMinutes == 0 {
		p.LightBreakAfterMinutes = d.LightBreakAfterMinutes
	}
	if p.BreakMinutes == 0 {
		p.BreakMinutes = d.BreakMinutes
	}
	if p.MaxBlockMinutes == 0 {
		p.MaxBlockMinutes = d.MaxBlockMinutes
	}
	if p.CommuteMinutes == 0 {
		p.CommuteMinutes = d.CommuteMinutes
	}
	if p.MinHoleMinutes == 0 {
		p.MinHoleMinutes = d.MinHoleMinutes
	}
	return p
}

func importanceWeight(imp string) int {
	switch imp {
	case "high":
		return 3
	case "mid":
		return 2
	case "low":
		return 1
	default:
		return 1
	}
}

func isHighIntensity(t Task) bool {
	return (t.Category == "work" || t.Category == "study") && t.Importance == "high"
}

// specReturnCommuteHorizonMinutes is spec 8.1.3 (not a Params field).
func specReturnCommuteHorizonMinutes() int {
	return 60
}
