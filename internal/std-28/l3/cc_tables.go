package l3

import "fmt"


func ccLook(t map[int]string, v int) string {
	if s, ok := t[v]; ok {
		return s
	}
	return fmt.Sprintf("予約（0x%02X）", v)
}

const (
	ccALERT    = 0x01
	ccCALLPROC = 0x02
	ccPROG     = 0x03
	ccSETUP    = 0x05
	ccCONN     = 0x07
	ccSETUPACK = 0x0D
	ccCONNACK  = 0x0F
	ccUSERINFO = 0x20
	ccDISC     = 0x45
	ccREL      = 0x4D
	ccRELCOMP  = 0x5A
	ccFAC      = 0x62
	ccNOTIFY   = 0x6E
	ccSTATENQ  = 0x75
	ccINFO     = 0x7B
	ccSTATUS   = 0x7D
)

var ccMsgNames = map[int]string{
	ccALERT:    "呼出",
	ccCALLPROC: "呼設定受付",
	ccPROG:     "経過表示",
	ccSETUP:    "呼設定",
	ccCONN:     "応答",
	ccSETUPACK: "呼設定確認",
	ccCONNACK:  "応答確認",
	ccUSERINFO: "ユーザ情報",
	ccDISC:     "切断",
	ccREL:      "解放",
	ccRELCOMP:  "解放完了",
	ccFAC:      "ファシリティ",
	ccNOTIFY:   "通知",
	ccSTATENQ:  "状態問合",
	ccINFO:     "付加情報",
	ccSTATUS:   "状態表示",
}

const (
	ieShift      = 0x90
	ieMoreData   = 0xA0
	ieSendComp   = 0xA1
	ieRepeat     = 0xD0
	ieBearer     = 0x04
	ieCause      = 0x08
	ieCallState  = 0x14
	ieFacility   = 0x1C
	ieProgress   = 0x1E
	ieNotif      = 0x27
	ieDisplay    = 0x28
	ieKeypad     = 0x2C
	ieSignal     = 0x34
	ieCalling    = 0x6C
	ieCallingSub = 0x6D
	ieCalled     = 0x70
	ieCalledSub  = 0x71
	ieRedirect   = 0x74
	ieLLC        = 0x7C
	ieHLC        = 0x7D
	ieUserUser   = 0x7E
	ieAOC        = 0x500 | 0x01
	iePSID       = 0x500 | 0x41
	ieManual     = 0x500 | 0x42
	ieCommType   = 0x500 | 0x43
)

var ccIENames = map[int]string{
	ieShift:      "固定シフト",
	ieMoreData:   "モアデータ",
	ieSendComp:   "送信完了",
	ieRepeat:     "繰り返し識別子",
	ieBearer:     "伝達能力",
	ieCause:      "理由表示",
	ieCallState:  "呼状態",
	ieFacility:   "ファシリティ",
	ieProgress:   "経過識別子",
	ieNotif:      "通知識別子",
	ieDisplay:    "表示",
	ieKeypad:     "キーパッドファシリティ",
	ieSignal:     "シグナル",
	ieCalling:    "発番号",
	ieCallingSub: "発サブアドレス",
	ieCalled:     "着番号",
	ieCalledSub:  "着サブアドレス",
	ieRedirect:   "転送元番号",
	ieLLC:        "低位レイヤ整合性",
	ieHLC:        "高位レイヤ整合性",
	ieUserUser:   "ユーザ・ユーザ",
	ieAOC:        "料金通知",
	iePSID:       "PS 番号",
	ieManual:     "手動発信識別子",
	ieCommType:   "通信種別",
}

type ccDirSpec int

const (
	ccBoth ccDirSpec = iota
	ccUpOnly
	ccDownOnly
)

type ccIESpec struct {
	id        int
	mandatory bool
	dir       ccDirSpec
}

type ccMsgSpec struct {
	dir ccDirSpec
	ies []ccIESpec
}

func ccO(id int, d ccDirSpec) ccIESpec { return ccIESpec{id, false, d} }
func ccM(id int, d ccDirSpec) ccIESpec { return ccIESpec{id, true, d} }

var ccRelIEs = []ccIESpec{
	ccO(ieCause, ccBoth), ccO(ieFacility, ccBoth), ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly),
	ccO(ieShift, ccDownOnly), ccO(ieAOC, ccDownOnly),
}

var ccMsgSpecs = map[int]ccMsgSpec{
	ccALERT:    {ccBoth, []ccIESpec{ccO(ieFacility, ccBoth), ccO(ieProgress, ccBoth), ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly)}},
	ccCALLPROC: {ccBoth, []ccIESpec{ccO(ieProgress, ccBoth), ccO(ieDisplay, ccDownOnly)}},
	ccCONN: {ccBoth, []ccIESpec{ccO(ieBearer, ccBoth), ccO(ieFacility, ccBoth), ccO(ieProgress, ccBoth),
		ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly), ccO(ieLLC, ccBoth)}},
	ccCONNACK: {ccBoth, []ccIESpec{ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly)}},
	ccDISC: {ccBoth, []ccIESpec{ccM(ieCause, ccBoth), ccO(ieFacility, ccBoth), ccO(ieProgress, ccDownOnly),
		ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly), ccO(ieShift, ccDownOnly), ccO(ieAOC, ccDownOnly)}},
	ccFAC: {ccBoth, []ccIESpec{ccM(ieFacility, ccBoth), ccO(ieDisplay, ccDownOnly)}},
	ccINFO: {ccBoth, []ccIESpec{ccO(ieSendComp, ccUpOnly), ccO(ieDisplay, ccDownOnly), ccO(ieKeypad, ccUpOnly),
		ccO(ieSignal, ccDownOnly), ccO(ieCalled, ccUpOnly), ccO(ieShift, ccUpOnly), ccO(ieCommType, ccUpOnly)}},
	ccPROG:    {ccBoth, []ccIESpec{ccO(ieCause, ccBoth), ccM(ieProgress, ccBoth), ccO(ieDisplay, ccDownOnly)}},
	ccREL:     {ccBoth, ccRelIEs},
	ccRELCOMP: {ccBoth, ccRelIEs},
	ccSETUP: {ccBoth, []ccIESpec{ccO(ieSendComp, ccUpOnly), ccO(ieRepeat, ccBoth), ccM(ieBearer, ccBoth),
		ccO(ieFacility, ccBoth), ccO(ieProgress, ccBoth), ccO(ieDisplay, ccDownOnly), ccO(ieKeypad, ccUpOnly),
		ccO(ieSignal, ccDownOnly), ccO(ieCalling, ccBoth), ccO(ieCallingSub, ccBoth), ccO(ieCalled, ccBoth),
		ccO(ieCalledSub, ccBoth), ccO(ieRedirect, ccDownOnly), ccO(ieLLC, ccBoth), ccO(ieHLC, ccBoth),
		ccO(ieShift, ccUpOnly), ccO(iePSID, ccUpOnly), ccO(ieManual, ccUpOnly)}},
	ccSETUPACK: {ccDownOnly, []ccIESpec{ccO(ieProgress, ccDownOnly), ccO(ieDisplay, ccDownOnly), ccO(ieSignal, ccDownOnly)}},
	ccSTATUS:   {ccBoth, []ccIESpec{ccM(ieCause, ccBoth), ccM(ieCallState, ccBoth), ccO(ieDisplay, ccDownOnly)}},
	ccSTATENQ:  {ccBoth, []ccIESpec{ccO(ieDisplay, ccDownOnly)}},
	ccNOTIFY:   {ccDownOnly, []ccIESpec{ccM(ieNotif, ccDownOnly), ccO(ieDisplay, ccDownOnly)}},
	ccUSERINFO: {ccBoth, []ccIESpec{ccO(ieMoreData, ccBoth), ccM(ieUserUser, ccBoth)}},
}

var ccRepeatable = map[int]int{
	ieProgress: 2,
	ieBearer:   2,
	ieLLC:      4,
	ieRedirect: 2,
	ieRepeat:   2,
	ieShift:    8,
}

var ccPrivateOnlyIE = map[int]bool{
	ieMoreData: true, ieSendComp: true, ieDisplay: true, ieKeypad: true,
	iePSID: true, ieManual: true, ieCommType: true,
}

var ccCodingStd = map[int]string{0: "RCR 標準", 2: "予約", 3: "網特有標準"}

var ccCodingStdLHC = map[int]string{0: "RCR 標準", 1: "ISO／IEC 標準", 2: "国内標準", 3: "網側定義の標準"}

var ccBCCap = map[int]string{0x00: "音声", 0x08: "非制限デジタル情報", 0x09: "予約（制限デジタル情報）", 0x10: "3.1kHz オーディオ"}

var ccLLCCap = map[int]string{0x00: "音声", 0x08: "非制限デジタル情報", 0x09: "予約（制限デジタル情報）",
	0x10: "3.1kHz オーディオ", 0x11: "トーン／アナウンスを伴う非制限デジタル情報（7kHz オーディオ）", 0x18: "ビデオ"}

var ccBCRate = map[int]string{0x07: "予約（回線交換 8kbit/s）", 0x0A: "予約（回線交換 16kbit/s）", 0x0C: "回線交換 32kbit/s", 0x10: "回線交換 64kbit/s"}

var ccLLCRate = map[int]string{0x00: "予約（パケット交換モード用）", 0x07: "予約（8kbit/s）", 0x0A: "予約（16kbit/s）",
	0x0C: "32kbit/s", 0x10: "64kbit/s", 0x11: "予約（2×64kbit/s）", 0x13: "予約（384kbit/s）", 0x15: "予約（1536kbit/s）",
	0x17: "予約（1920kbit/s）", 0x18: "予約（マルチレート）"}

var ccBCL1 = map[int]string{0x01: "TTC 標準速度整合（JT-V110／JT-X30）", 0x04: "G.726 32kbit/s ADPCM", 0x07: "ITU-T 非標準速度整合"}

var ccLLCL1 = map[int]string{0x01: "TTC 標準速度整合（JT-V110／JT-X30）", 0x02: "JT-G711 μ-law", 0x03: "G.711 A-law",
	0x04: "G.726 32kbit/s ADPCM", 0x05: "JT-H221 と JT-H242", 0x06: "JT-H223 と JT-H245", 0x07: "TTC 非標準速度整合",
	0x08: "TTC 標準速度整合（JT-V120）", 0x09: "TTC 標準速度整合（JT-X31）"}

var ccBCUserRate = map[int]string{0x00: "JT-I461 の E ビットまたはインバンド交渉", 0x03: "2.4kbit/s", 0x05: "4.8kbit/s",
	0x06: "7.2kbit/s", 0x07: "8kbit/s", 0x08: "9.6kbit/s", 0x09: "14.4kbit/s", 0x0A: "16kbit/s", 0x0B: "19.2kbit/s",
	0x0C: "32kbit/s", 0x0E: "48kbit/s", 0x0F: "56kbit/s"}

var ccLLCUserRate = map[int]string{0x00: "JT-I461 の E ビットまたはインバンド交渉", 0x01: "0.6kbit/s", 0x02: "1.2kbit/s",
	0x03: "2.4kbit/s", 0x04: "3.6kbit/s", 0x05: "4.8kbit/s", 0x06: "7.2kbit/s", 0x07: "8kbit/s", 0x08: "9.6kbit/s",
	0x09: "14.4kbit/s", 0x0A: "16kbit/s", 0x0B: "19.2kbit/s", 0x0C: "32kbit/s", 0x0D: "38.4kbit/s", 0x0E: "48kbit/s",
	0x0F: "56kbit/s", 0x10: "64kbit/s", 0x12: "57.6kbit/s", 0x13: "28.8kbit/s", 0x14: "24kbit/s", 0x15: "0.1345kbit/s",
	0x16: "0.100kbit/s", 0x17: "0.075／1.2kbit/s", 0x18: "1.2／0.075kbit/s", 0x19: "0.050kbit/s", 0x1A: "0.075kbit/s",
	0x1B: "0.110kbit/s", 0x1C: "0.150kbit/s", 0x1D: "0.200kbit/s", 0x1E: "0.300kbit/s", 0x1F: "12kbit/s"}

var ccBCInterRate = map[int]string{0: "未使用", 1: "予約（8kbit/s）", 2: "予約（16kbit/s）", 3: "予約（32kbit/s）"}
var ccLLCInterRate = map[int]string{0: "未使用", 1: "8kbit/s", 2: "16kbit/s", 3: "32kbit/s"}
var ccStopBits = map[int]string{0: "未使用", 1: "1 ビット", 2: "1.5 ビット", 3: "2 ビット"}
var ccDataBits = map[int]string{0: "未使用", 1: "5 ビット", 2: "7 ビット", 3: "8 ビット"}
var ccParity = map[int]string{0: "奇数", 2: "偶数", 3: "無", 4: "0 に強制", 5: "1 に強制"}

var ccModem = map[int]string{0x11: "V.21", 0x12: "V.22", 0x13: "V.22bis", 0x14: "V.23", 0x15: "V.26", 0x16: "V.26bis",
	0x17: "V.26ter", 0x18: "V.27", 0x19: "V.27bis", 0x1A: "V.27ter", 0x1B: "V.29", 0x1C: "V.32", 0x1E: "V.34"}

func ccModemName(v int, llc bool) string {
	switch {
	case v <= 0x05:
		return "国内使用"
	case v >= 0x20 && v <= 0x2F:
		return "国内使用"
	case v >= 0x30:
		return "ユーザ特有"
	}
	if !llc && (v == 0x19 || v == 0x1E) {
		return ccLook(nil, v)
	}
	return ccLook(ccModem, v)
}

var ccLLCL2 = map[int]string{0x01: "ISO 1745 基本モード", 0x02: "RCR STD-28", 0x06: "JT-X25 リンクレイヤ", 0x07: "X.25 マルチリンク",
	0x08: "拡張 LAPB（T.71）", 0x09: "HDLC ARM", 0x0A: "HDLC NRM", 0x0B: "HDLC ABM", 0x0C: "LAN ロジカルコントロール（ISO 8802/2）",
	0x0D: "JT-X75 SLP", 0x0E: "JT-Q922", 0x0F: "JT-Q922 のコア仕様", 0x10: "ユーザ特有", 0x11: "ISO 7776 DTE-DTE"}

var ccLLCL3 = map[int]string{0x06: "JT-X25 パケットレイヤ", 0x07: "ISO/IEC 8208", 0x08: "X.223／ISO 8878", 0x09: "ISO/IEC 8743",
	0x0A: "T.70 ミニマムネットワークレイヤ", 0x0B: "ISO/IEC TR9577", 0x10: "ユーザ特有"}

var ccPacketSize = map[int]string{4: "16 オクテット", 5: "32 オクテット", 6: "64 オクテット", 7: "128 オクテット", 8: "256 オクテット",
	9: "512 オクテット", 10: "1024 オクテット", 11: "2048 オクテット", 12: "4096 オクテット"}

var ccCallStates = map[int]string{0: "空き（P0／C0）", 1: "発呼（P1／C1）", 2: "分割発呼（P2／C2）", 3: "発呼受付（P3／C3）",
	4: "呼出通知（P4／C4）", 6: "着呼（P6／C6）", 7: "呼出中（P7／C7）", 8: "応答（P8／C8）", 9: "着呼受付（P9／C9）",
	10: "通信中（P10／C10）", 11: "切断要求（P11／C11）", 12: "切断通知（P12／C12）", 19: "解放要求（P19／C19）"}

var ccNumType = map[int]string{0: "不定", 1: "国際番号", 2: "国内番号", 3: "網特有番号", 4: "拡張用に予約", 7: "拡張用に予約"}
var ccNumPlan = map[int]string{0: "不定", 1: "ISDN／電話番号計画", 8: "国内番号計画", 9: "私設網番号計画", 15: "拡張用に予約"}
var ccPresent = map[int]string{0: "表示可", 1: "表示不可", 2: "相互接続条件により表示できる番号なし"}
var ccScreen = map[int]string{0: "PS 投入・網検証なし", 1: "PS 投入・網検証あり成功", 2: "PS 投入・網検証失敗", 3: "網投入"}
var ccRedirReason = map[int]string{0: "不定", 1: "ビジー時着信転送", 2: "無応答時着信転送", 3: "圏外・電源断時着信転送",
	10: "着信 DTE による呼毎着信転送", 15: "無条件着信転送"}
var ccSubType = map[int]string{0: "NSAP（X.213／ISO 8348 AD2）", 2: "ユーザ特有サブアドレス"}

var ccLocation = map[int]string{0: "ユーザ", 1: "ローカルユーザ収容私設網（自分側）", 2: "ローカルユーザ収容公衆網（自分側）",
	3: "中継網", 4: "リモートユーザ収容公衆網（相手側）", 5: "リモートユーザ収容私設網（相手側）", 7: "国際網", 10: "インタワーキング先の網"}
var ccProgLocation = map[int]string{0: "ユーザ", 1: "ローカルユーザ収容私設網（自分側）", 2: "ローカルユーザ収容公衆網（自分側）",
	4: "リモートユーザ収容公衆網（相手側）", 5: "リモートユーザ収容私設網（相手側）", 10: "インタワーキング先の網"}

var ccCauseRec = map[int]string{0x05: "第二世代コードレス電話システム標準", 0x08: "オプション"}

var ccCauseClass = []string{"正常イベントクラス", "正常イベントクラス", "リソース使用不可クラス", "サービス利用不可クラス",
	"サービス未提供クラス", "無効メッセージクラス", "手順誤り", "インタワーキングクラス"}

var ccCauses = map[int]string{
	1: "欠番", 2: "中継網ルートなし", 3: "相手へのルートなし", 6: "チャネル利用不可", 7: "呼が設定済のチャネルへの着呼",
	16: "正常切断", 17: "着ユーザビジー", 18: "着ユーザレスポンスなし", 19: "着ユーザ呼出中／応答なし", 20: "加入者不在",
	21: "通信拒否", 22: "相手端末番号変更", 26: "選択されなかったユーザの切断復旧", 27: "相手端末故障中", 28: "無効番号フォーマット",
	29: "ファシリティ拒否", 30: "状態問合への応答", 31: "その他の正常クラス",
	34: "利用可回線なし", 38: "網障害", 41: "一時的障害", 42: "交換機輻輳", 43: "アクセス情報廃棄", 44: "要求回線利用不可",
	47: "その他のリソース使用不可クラス",
	49: "QOS 利用不可", 50: "要求ファシリティ未契約", 57: "伝達能力不許可", 58: "現在利用不可伝達能力",
	63: "その他のサービス又はオプションの利用不可クラス",
	65: "未提供伝達能力指定", 66: "未提供チャネルタイプ指定", 69: "未提供ファシリティ要求", 70: "制限デジタル情報伝達能力のみ可能",
	79: "その他のサービス又はオプションの未提供クラス",
	81: "無効呼番号使用", 82: "無効チャネル番号使用", 83: "指定された中断呼識別番号未使用", 84: "中断呼識別番号使用中",
	85: "中断呼なし", 86: "指定中断呼切断復旧", 88: "端末属性不一致", 91: "無効中継網選択", 95: "その他の無効メッセージクラス",
	96: "必須情報要素不足", 97: "メッセージ種別未定義又は未提供", 98: "呼状態とメッセージ不一致又はメッセージ種別未定義",
	99: "情報要素未定義", 100: "無効情報要素", 101: "呼状態とメッセージ不一致", 102: "タイマ満了による回復",
	111: "その他の手順誤りクラス",
	127: "その他のインタワーキングクラス",
}

var ccProgDesc = map[int]string{1: "呼が ISDN エンド・エンドでない（以降の経過情報はインバンド）", 2: "非 ISDN 着側アドレス",
	3: "非 ISDN 発側アドレス", 4: "呼の ISDN への復帰", 5: "インタワーキングによりテレコミュニケーションサービスが変更された",
	8: "インバンド信号ないし適当なパターンが利用可能"}

var ccSignals = map[int]string{0x00: "ダイヤルトーンオン", 0x01: "呼出音オン", 0x02: "割込みトーンオン", 0x03: "網輻輳トーンオン",
	0x04: "ビジートーンオン", 0x05: "確認トーンオン", 0x06: "応答トーンオン", 0x07: "コールウェイティングトーンオン",
	0x08: "オフフック警告トーンオン", 0x3F: "トーンオフ", 0x40: "呼出オンパターン 0", 0x41: "呼出オンパターン 1",
	0x42: "呼出オンパターン 2", 0x43: "呼出オンパターン 3", 0x44: "呼出オンパターン 4", 0x45: "呼出オンパターン 5",
	0x46: "呼出オンパターン 6", 0x47: "呼出オンパターン 7", 0x4F: "呼出オフ"}

var ccNotifs = map[int]string{0: "ユーザ中断", 1: "ユーザ再開"}

var ccHLCInterp = map[int]string{4: "最初の高位レイヤ特性識別を使用"}
var ccHLCPres = map[int]string{1: "高位レイヤプロトコルプロファイル"}

var ccHLC = map[int]string{0x01: "電話", 0x04: "G2／3 ファクシミリ", 0x21: "G4 ファクシミリ（クラス 1）",
	0x24: "G4 ファクシミリ（クラス 2 と 3）", 0x28: "（削除された F.200 シリーズ）", 0x31: "（削除された F.200 シリーズ）",
	0x32: "シンタックスベースのビデオテックス", 0x33: "インタワークする国際ビデオテックス", 0x35: "テレテックスサービス",
	0x38: "メッセージハンドリングシステムズ（MHS）", 0x41: "OSI アプリケーション", 0x42: "FTAM アプリケーション",
	0x5E: "予約（保守）", 0x5F: "予約（マネージメント）", 0x60: "テレビ電話", 0x61: "テレビ会議", 0x62: "オーディオグラフィック会議",
	0x68: "マルチメディアサービス", 0x7F: "予約"}

func ccHLCName(v int, ext bool) string {
	if (v >= 0x63 && v <= 0x67) || (v >= 0x69 && v <= 0x6F) {
		return "オーディオビジュアルサービスのために予約済"
	}
	if ext && (v == 0x5E || v == 0x5F) {
		return "割当不可"
	}
	return ccLook(ccHLC, v)
}

var ccHLCNational = map[int]string{0x01: "静止画映像伝送装置（JJ-41.10）"}
var ccHLCAV = map[int]string{0x01: "JT-H221 の初期チャネルの能力設定", 0x02: "JT-H221 の第二チャネルの能力設定",
	0x21: "3.1kHz オーディオまたは音声の呼に関連する初期チャネルの能力設定"}

func ccUUProto(v int) string {
	switch v {
	case 0x00:
		return "ユーザ特有プロトコル"
	case 0x01:
		return "OSI 高位レイヤプロトコル"
	case 0x02:
		return "X.244"
	case 0x03:
		return "システム管理コンバージェンス機能のために予約済"
	case 0x04:
		return "IA5 キャラクタ"
	case 0x05:
		return "X.208/209 符号化ユーザ情報"
	case 0x07:
		return "JT-V120 速度整合"
	case 0x08:
		return "RCR STD-28 呼制御メッセージ"
	case 0x40:
		return "国内用"
	case 0x41:
		return "国内用 X.208/209（ASN.1）"
	case 0x42:
		return "国内用 PBX 間共通チャネル形インタフェース"
	case 0x43:
		return "国内用 特定アプリケーション識別の共通フォーマット"
	}
	switch {
	case v >= 0x44 && v <= 0x4F:
		return "国内用"
	case (v >= 0x10 && v <= 0x3F) || (v >= 0x50 && v <= 0xFE):
		return "他のネットワーク・レイヤ 3 プロトコルのために予約済"
	}
	return ccLook(nil, v)
}

var ccAOCType = map[int]string{2: "合計料金"}
var ccManual = map[int]string{1: "PS 側で発信音を確認することが可能"}
var ccCommType = map[int]string{0: "通話", 1: "通話以外"}
var ccRepeatInd = map[int]string{2: "優先順に並べる"}
var ccShiftCS = map[int]string{0: "コード群 0（適用できない）", 5: "コード群 5（国内特有情報要素）",
	6: "コード群 6（網特有情報要素）", 7: "コード群 7（ユーザ特有情報要素）"}

var ccCallSvc = map[int]string{1: "BCD13 桁以下", 2: "16 進 7 桁", 3: "16 進 13 桁", 4: "BCD13 桁以下の国内番号",
	5: "拡張呼出サービス種別", 6: "オプション", 7: "オプション"}
var ccExtCallSvc = map[int]string{2: "BCD12 桁以下（自営用独自の番号計画）", 4: "CS 内付加サービスでの着信"}

var ccProtoProfile = map[int]string{0x11: "リモートオペレーションプロトコル", 0x12: "予約（CMIP）", 0x13: "予約（ACSE）"}
var ccCompTags = map[byte]string{0xA1: "インボーク", 0xA2: "リターンリザルト", 0xA3: "リターンエラー", 0xA4: "リジェクト"}
var ccQ950Errors = map[int]string{0x00: "ユーザ未契約", 0x03: "提供不可", 0x05: "情報内容不十分", 0x07: "サービス提供不可状態",
	0x08: "基本サービスによるサービス提供不可", 0x0A: "相互作用の許されない付加サービス", 0x0B: "一時的リソース利用不可", 0x2B: "手順誤り"}
var ccProblemTags = map[byte]string{0x80: "一般プロブレム", 0x81: "インボークプロブレム", 0x82: "リターンリザルトプロブレム", 0x83: "リターンエラープロブレム"}
var ccProblems = map[byte]map[int]string{
	0x80: {0: "認識されないコンポーネント", 1: "誤ったコンポーネント", 2: "誤った構成のコンポーネント"},
	0x81: {0: "重複しているインボケーション", 1: "認識されないオペレーション", 2: "誤ったアーギュメント", 3: "リソース制限",
		4: "開始者解放", 5: "認識されないリンク識別子", 6: "期待されないリンク応答", 7: "期待されないチャイルドオペレーション"},
	0x82: {0: "認識されないインボケーション", 1: "リザルトレスポンスを期待しない", 2: "誤ったリザルト"},
	0x83: {0: "認識されないインボケーション", 1: "エラーレスポンスを期待しない", 2: "認識されないエラー", 3: "期待されないエラー", 4: "誤ったパラメータ"},
}

var ccOIDs = map[string]string{
	"02 83 38 8C 9A 5C 41 01 01": "PB 音",
	"02 83 38 8C 9A 5C 41 01 02": "再発呼型チャネル切替（ハンドオーバ）",
	"02 83 38 8C 9A 5C 41 01 03": "自営用再発呼型チャネル切替（自営用ハンドオーバ）",
}

const ccRCRErrorOIDPrefix = "02 83 38 8C 9A 5C 41 02"
