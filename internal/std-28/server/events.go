package server

const System = "std-28"

const (
	EvSnapshot    = "snapshot"
	EvStation     = "station"
	EvStationGone = "station_gone"
	EvLog         = "log"
	EvMeta        = "meta"
	EvRec         = "rec"
	EvSlots       = "std28slots"
	EvConst       = "std28const"
	EvLCCH        = "std28lcch"
	EvL3          = "std28l3"
	EvCall        = "std28call"
	EvFollow      = "std28follow"
	EvCS          = "std28cs"
)

type Event struct {
	Type     string    `json:"type"`
	Idx      int       `json:"idx"`
	Snapshot *Snapshot `json:"snapshot,omitempty"`
	Meta     *Meta     `json:"meta,omitempty"`
	Station  *Station  `json:"station,omitempty"`
	Log      *LogLine  `json:"log,omitempty"`
	Rec      *Rec      `json:"rec,omitempty"`
	Data     any       `json:"data,omitempty"`
}

type Field struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type SlotState struct {
	Slot int    `json:"slot"`
	Dir  string `json:"dir"`
	Phys string `json:"phys"`
	Ch string `json:"ch"`
	Method string  `json:"method"`
	SNR    float64 `json:"snr_db"`
	CFO    float64 `json:"cfo_hz"`
	Level  float64 `json:"level_db"`
	TSec   float64 `json:"t_sec"`
	N  int `json:"n"`
	OK int `json:"ok"`
	CS string `json:"cs,omitempty"`
	PS string `json:"ps,omitempty"`
	Call    int  `json:"call"`
	Privacy bool `json:"privacy"`
}

type SlotRec struct {
	Idx    int     `json:"idx"`
	TSec   float64 `json:"t_sec"`
	Slot   int     `json:"slot"`
	Pair   int     `json:"pair"`
	Dir    string  `json:"dir"`
	Phys   string  `json:"phys"`
	Ch     string  `json:"ch"`
	Method string  `json:"method"`
	SNR    float64 `json:"snr_db"`
	CFO    float64 `json:"cfo_hz"`
	Score  float64 `json:"score"`
	Call   int     `json:"call"`
}

type SlotBatch struct {
	Idx   int       `json:"idx"`
	Items []SlotRec `json:"items"`
}

type ConstRec struct {
	Idx    int       `json:"idx"`
	TSec   float64   `json:"t_sec"`
	Slot   int       `json:"slot"`
	Ch     string    `json:"ch"`
	Method string    `json:"method"`
	Points []float32 `json:"points"`
}

type LCCHRec struct {
	No      int64    `json:"no"`
	Idx     int      `json:"idx"`
	MHz     float64  `json:"mhz"`
	Carrier int      `json:"carrier"`
	TSec    float64  `json:"t_sec"`
	Slot    int      `json:"slot"`
	Dir     string   `json:"dir"`
	Ch      string   `json:"ch"`
	Method  string   `json:"method"`
	CS      string   `json:"cs,omitempty"`
	PS      string   `json:"ps,omitempty"`
	Type    int      `json:"msg_type"`
	Name    string   `json:"name"`
	Text    string   `json:"text"`
	Fields  []Field  `json:"fields"`
	Notes   []string `json:"notes,omitempty"`
	Hex     string   `json:"hex"`
	Repeat int `json:"repeat"`
	Assign *AssignRec `json:"assign,omitempty"`
	Paged  []string   `json:"paged,omitempty"`
	Radio string `json:"radio,omitempty"`
	Dis *Dissection `json:"dis,omitempty"`
}

type AssignRec struct {
	Carrier int     `json:"carrier"`
	MHz     float64 `json:"mhz"`
	Slot    int     `json:"slot"`
	What    string  `json:"what"`
}

type IERec struct {
	ID     int     `json:"id"`
	Name   string  `json:"name"`
	Fields []Field `json:"fields"`
	Hex    string  `json:"hex"`
}

type L3Rec struct {
	No       int64      `json:"no"`
	Idx      int        `json:"idx"`
	MHz      float64    `json:"mhz"`
	Carrier  int        `json:"carrier"`
	TSec     float64    `json:"t_sec"`
	Slot     int        `json:"slot"`
	Pair     int        `json:"pair"`
	Dir      string     `json:"dir"`
	Via      string     `json:"via"`
	Call     int        `json:"call"`
	Proto    string     `json:"proto"`
	Type     int        `json:"msg_type"`
	Name     string     `json:"name"`
	CallRef  int        `json:"call_ref"`
	Text     string     `json:"text"`
	IEs      []IERec    `json:"ies"`
	Notes    []string   `json:"notes,omitempty"`
	Hex      string     `json:"hex"`
	Assign   *AssignRec `json:"assign,omitempty"`
	Key      string     `json:"key,omitempty"`
	Called   string     `json:"called,omitempty"`
	Calling  string     `json:"calling,omitempty"`
	PSNumber string     `json:"ps_number,omitempty"`
	Release  bool       `json:"release"`
	L2  string      `json:"l2,omitempty"`
	Dis *Dissection `json:"dis,omitempty"`
}

type CallRec struct {
	No      int     `json:"no"`
	Idx     int     `json:"idx"`
	MHz     float64 `json:"mhz"`
	Carrier int     `json:"carrier"`
	Pair    int     `json:"pair"`
	TSec    float64 `json:"t_sec"`
	EndTSec float64 `json:"end_t_sec"`
	Sec     float64 `json:"sec"`
	Open    bool    `json:"open"`
	CS       string `json:"cs,omitempty"`
	PS       string `json:"ps,omitempty"`
	PSNumber string `json:"ps_number,omitempty"`
	Called   string `json:"called,omitempty"`
	Calling  string `json:"calling,omitempty"`
	Key     string `json:"key,omitempty"`
	KeyFrom string `json:"key_from,omitempty"`
	Follow string `json:"follow,omitempty"`
	DownOK  int `json:"down_ok"`
	DownBad int `json:"down_bad"`
	UpOK    int `json:"up_ok"`
	UpBad   int `json:"up_bad"`
	Sync    int `json:"sync"`
	FACCH   int `json:"facch"`
	L3      int `json:"l3"`
	VoiceSec float64 `json:"voice_sec"`
	State string `json:"state"`
	Route string `json:"route"`
	Purpose string `json:"purpose,omitempty"`
	Methods map[string]int `json:"methods"`
	SNR     float64        `json:"snr_db"`
	SNRDown float64        `json:"snr_down_db"`
	SNRUp   float64        `json:"snr_up_db"`
	CFO     float64        `json:"cfo_hz"`
	Trend []TrendPt `json:"trend"`
	LastMsg   string `json:"last_msg,omitempty"`
	Release   bool   `json:"release"`
	EndReason string `json:"end_reason,omitempty"`
	Base  string `json:"base,omitempty"`
	Name  string `json:"name,omitempty"`
	Audio bool   `json:"audio"`
}

type TrendPt struct {
	T   float64 `json:"t"`
	SNR float64 `json:"snr"`
	CFO float64 `json:"cfo"`
}

type CSRec struct {
	CS       string  `json:"cs"`
	Text     string  `json:"text"`
	System   string  `json:"system"`
	Add      int     `json:"add"`
	Public   bool    `json:"public"`
	Controls []int   `json:"controls"`
	Carriers []int   `json:"carriers"`
	Radio    string  `json:"radio,omitempty"`
	PS       int     `json:"ps"`
	Calls    int     `json:"calls"`
	TSec     float64 `json:"t_sec"`
	LastTSec float64 `json:"last_t_sec"`
}

type FollowRec struct {
	No      int64   `json:"no"`
	Idx     int     `json:"idx"`
	TSec    float64 `json:"t_sec"`
	FromMHz float64 `json:"from_mhz"`
	What    string  `json:"what"`
	Carrier int     `json:"carrier"`
	MHz     float64 `json:"mhz"`
	Slot    int     `json:"slot"`
	CS      string  `json:"cs,omitempty"`
	PS      string  `json:"ps,omitempty"`
	Key     string  `json:"key,omitempty"`
	Result string `json:"result"`
}

type LogLine struct {
	TSec  float64 `json:"t_sec"`
	Idx   int     `json:"idx"`
	Group string  `json:"group"`
	Level string  `json:"level"`
	Text  string  `json:"text"`
}

type Rec struct {
	Base   string  `json:"base"`
	Name   string  `json:"name"`
	Idx    int     `json:"idx"`
	TSec   float64 `json:"t_sec"`
	Open   bool    `json:"open"`
	Reason string  `json:"reason"`
	Sec    float64 `json:"sec,omitempty"`
	Audio  bool    `json:"audio,omitempty"`
}

type InputMeta struct {
	ID         string  `json:"id"`
	Label      string  `json:"label"`
	Input      string  `json:"input"`
	CenterMHz  float64 `json:"center_mhz"`
	SampleRate float64 `json:"sample_rate"`
	GainDB     float64 `json:"gain_db"`
	AGC        bool    `json:"agc"`
	Finished   bool    `json:"finished"`
}

type Meta struct {
	Input      string      `json:"input"`
	CenterMHz  float64     `json:"center_mhz"`
	SampleRate float64     `json:"sample_rate"`
	GainDB     float64     `json:"gain_db"`
	Channels   []float64   `json:"channels"`
	LogDir     string      `json:"log_dir"`
	T0WallMS   int64       `json:"t0_wall_ms"`
	Estimated  bool        `json:"t0_estimated"`
	Finished   bool        `json:"finished"`
	Network    bool        `json:"network"`
	Scan       bool        `json:"scan"`
	Inputs     []InputMeta `json:"inputs"`
	System     string      `json:"system"`
	SymbolRate float64     `json:"symbol_rate"`
	AudioRate  int         `json:"audio_rate"`
	Follow     bool        `json:"follow"`
	NoIQ       bool        `json:"no_iq"`
	CPU float64 `json:"cpu"`
}

type Station struct {
	Idx       int            `json:"idx"`
	MHz       float64        `json:"mhz"`
	OffsetHz  float64        `json:"offset_hz"`
	Watched   bool           `json:"watched"`
	Synced    bool           `json:"synced"`
	Recording bool           `json:"recording"`
	LevelDB   *float64       `json:"level_db,omitempty"`
	LastTSec  float64        `json:"last_t_sec"`
	PosTSec   float64        `json:"pos_t_sec"`
	Note      string         `json:"note"`
	Ext       map[string]any `json:"ext"`

	Carrier int    `json:"carrier"`
	Use     string `json:"use"`
	Control bool     `json:"control"`
	CS      []CSSeen `json:"cs"`
	Bursts  int            `json:"bursts"`
	Weak    int            `json:"weak"`
	Good    int            `json:"good"`
	Methods map[string]int `json:"methods"`
	CFOHz float64 `json:"cfo_hz"`
	SNRdB float64 `json:"snr_db"`
	Slots [8]SlotState `json:"slots"`
	Calls  int `json:"calls"`
	Active int `json:"active"`
	Follow    string `json:"follow,omitempty"`
	Overflows int    `json:"overflows"`
}

type CSSeen struct {
	CS     string  `json:"cs"`
	Text   string  `json:"text"`
	Public bool    `json:"public"`
	N      int     `json:"n"`
	TSec   float64 `json:"t_sec"`
}

type Snapshot struct {
	Generator string         `json:"generator"`
	Meta      Meta           `json:"meta"`
	Stations  []Station      `json:"stations"`
	Logs      []LogLine      `json:"logs"`
	Recs      []Rec          `json:"recs"`
	Ext       map[string]any `json:"ext"`
}
