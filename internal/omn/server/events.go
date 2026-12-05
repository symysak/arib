package server

const System = "omn"

const (
	EvSnapshot    = "snapshot"
	EvStation     = "station"
	EvStationGone = "station_gone"
	EvLog         = "log"
	EvMeta        = "meta"
	EvRec         = "rec"
	EvMsg         = "omnmsg"
	EvCall        = "omncall"
	EvConst       = "omnconst"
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

type MsgRec struct {
	No       int64   `json:"no"`
	Idx      int     `json:"idx"`
	MHz      float64 `json:"mhz"`
	TSec     float64 `json:"t_sec"`
	LastTSec float64 `json:"last_t_sec"`
	Rep      int     `json:"rep"`
	Slot     int     `json:"slot"`
	Type     string  `json:"type"`
	Kind     string  `json:"kind"`
	Label    string  `json:"label"`
	Text     string  `json:"text"`
	Hex      string  `json:"hex"`
	Pos      int     `json:"pos"`
	Errs     int     `json:"errs"`
	Call int64 `json:"call"`
}

type CallRec struct {
	No      int64   `json:"no"`
	Idx     int     `json:"idx"`
	MHz     float64 `json:"mhz"`
	Slot    int     `json:"slot"`
	TSec    float64 `json:"t_sec"`
	EndTSec float64 `json:"end_t_sec"`
	Sec     float64 `json:"sec"`
	Open    bool    `json:"open"`
	Setup     string  `json:"setup"`
	SetupTSec float64 `json:"setup_t_sec"`
	SetupMsg  int64   `json:"setup_msg"`
	Frames   int     `json:"frames"`
	Units    int     `json:"units"`
	UnitsOK  int     `json:"units_ok"`
	Audio    bool    `json:"audio"`
	AudioSec float64 `json:"audio_sec"`
	Base     string  `json:"base"`
	Name     string  `json:"name"`
	Reason   string  `json:"reason"`
	Stats    string  `json:"stats"`
	Codec    string  `json:"codec"`
}

type ConstRec struct {
	Idx    int       `json:"idx"`
	TSec   float64   `json:"t_sec"`
	Slot   int       `json:"slot"`
	Kind   string    `json:"kind"`
	Score  float64   `json:"score"`
	Points []float64 `json:"points"`
}

type TrainRec struct {
	Train int    `json:"train"`
	Op    int    `json:"op"`
	OpRaw string `json:"op_raw"`
	Flag  bool   `json:"flag"`
	FlagTSec   float64 `json:"flag_t_sec"`
	FlagOnTSec float64 `json:"flag_on_t_sec"`
	OpTSec   float64 `json:"op_t_sec"`
	LastTSec float64 `json:"last_t_sec"`
	Polls    int     `json:"polls"`
}

type SlotStat struct {
	Slots int     `json:"slots"`
	Read  int     `json:"read"`
	FACCH int     `json:"facch"`
	CRCOK int     `json:"crc_ok"`
	TCH   int     `json:"tch"`
	Score float64 `json:"score"`
	Kind  string  `json:"kind"`
	Type  string  `json:"type"`
	Call  bool    `json:"call"`
	Busy  bool    `json:"busy"`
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
	Audio bool `json:"audio,omitempty"`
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
	Codec      string      `json:"codec"`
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
	Note      string         `json:"note"`
	Ext       map[string]any `json:"ext"`

	Locked bool    `json:"locked"`
	Acq    int     `json:"acq"`
	CFOHz  float64 `json:"cfo_hz"`
	Score  float64 `json:"score"`
	Resid  float64 `json:"resid"`
	Slots    int `json:"slots"`
	Read     int `json:"read"`
	CRCOK    int `json:"crc_ok"`
	FACCH    int `json:"facch"`
	Msgs     int `json:"msgs"`
	Calls    int `json:"calls"`
	Overflow int `json:"overflows"`
	Slot [4]SlotStat `json:"slot"`
	Trains []TrainRec `json:"trains"`
	NetTime     string  `json:"net_time"`
	NetTimeTSec float64 `json:"net_time_t_sec"`
	SFPos  int     `json:"sf_pos"`
	SFTSec float64 `json:"sf_t_sec"`
	LastMsgTSec float64 `json:"last_msg_t_sec"`
	Talking     bool    `json:"talking"`
	TalkSlot    int     `json:"talk_slot"`
}

type Snapshot struct {
	Generator string         `json:"generator"`
	Meta      Meta           `json:"meta"`
	Stations  []Station      `json:"stations"`
	Logs      []LogLine      `json:"logs"`
	Recs      []Rec          `json:"recs"`
	Ext       map[string]any `json:"ext"`
}
