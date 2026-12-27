package main

// i18nCatalog maps each English source string used by tr/trf to Traditional
// Chinese (zh-TW), Japanese (ja), and Korean (ko). Simplified Chinese (zh) and
// English (en) live inline at each call site.
var i18nCatalog = map[string]i18nEntry{
	" · %d reset this day": {
		zhTW: " · %d 個當天重置",
		ja:   " · 当日リセット %d 件",
		ko:   " · 당일 초기화 %d건",
	},
	" · %s%% deficit": {
		zhTW: " · %s%% 透支",
		ja:   " · %s%% 超過",
		ko:   " · %s%% 초과",
	},
	" · Daily target": {
		zhTW: " · 每日預算",
		ja:   " · 1日目安",
		ko:   " · 일일 예산",
	},
	" · Today": {
		zhTW: " · 今天",
		ja:   " · 今日",
		ko:   " · 오늘",
	},
	" · Updated ": {
		zhTW: " · 更新於 ",
		ja:   " · 更新 ",
		ko:   " · 업데이트 ",
	},
	" · click to refresh": {
		zhTW: " · 按一下重新整理",
		ja:   " · クリックで更新",
		ko:   " · 클릭하여 새로고침",
	},
	" · expires in %s": {
		zhTW: " · %s後到期",
		ja:   " · %s後に期限切れ",
		ko:   " · %s 후 만료",
	},
	" · sorted by reset time": {
		zhTW: " · 依重置時間排序",
		ja:   " · リセット時刻順",
		ko:   " · 초기화 시각순",
	},
	"%.0f%% deficit · out in %s": {
		zhTW: "超支 %.0f%% · %s耗盡",
		ja:   "%.0f%% 超過 · %sで枯渇",
		ko:   "%.0f%% 초과 · %s 후 소진",
	},
	"%.0f%% deficit · runs out early": {
		zhTW: "超支 %.0f%% · 提前耗盡",
		ja:   "%.0f%% 超過 · 早期枯渇見込み",
		ko:   "%.0f%% 초과 · 조기 소진 예상",
	},
	"%.0f%% in reserve · on pace": {
		zhTW: "寬裕 +%.0f%% · 穩健",
		ja:   "余裕 +%.0f%% · 順調",
		ko:   "여유 +%.0f%% · 안정",
	},
	"%.0f%% in reserve · use it": {
		zhTW: "寬裕 +%.0f%% · 可放心用",
		ja:   "余裕 +%.0f%% · 余裕あり",
		ko:   "여유 +%.0f%% · 여유 있음",
	},
	"%.0f%% left": {
		zhTW: "剩 %.0f%%",
		ja:   "残 %.0f%%",
		ko:   "%.0f%% 남음",
	},
	"%.0f%% used": {
		zhTW: "已用 %.0f%%",
		ja:   "使用 %.0f%%",
		ko:   "%.0f%% 사용",
	},
	"%.1f%%/day · %dd left": {
		zhTW: "%.1f%%/天 · 餘 %d 天",
		ja:   "%.1f%%/日 · 残 %d 日",
		ko:   "%.1f%%/일 · %d일 남음",
	},
	"%d calls": {
		zhTW: "%d次",
		ja:   "%d回",
		ko:   "%d회",
	},
	"%d cycles": {
		zhTW: "%d 個週期",
		ja:   "%d 件のサイクル",
		ko:   "주기 %d개",
	},
	"%d resets": {
		zhTW: "重置卡×%d",
		ja:   "リセット枠×%d",
		ko:   "초기화×%d",
	},
	"%d selected": {
		zhTW: "已選 %d 個",
		ja:   "%d 件選択",
		ko:   "%d개 선택됨",
	},
	"%s exp": {
		zhTW: "%s到期",
		ja:   "%s期限",
		ko:   "%s 만료",
	},
	"%s limit renewed": {
		zhTW: "%s 限額已重置",
		ja:   "%s の上限がリセットされました",
		ko:   "%s 한도가 초기화되었습니다",
	},
	"%s renewed": {
		zhTW: "%s 已重置",
		ja:   "%s がリセットされました",
		ko:   "%s 초기화됨",
	},
	"%s · %s exhausted (0%% left)": {
		zhTW: "%s · %s 已用盡（剩餘 0%%）",
		ja:   "%s · %s が枯渇しました（残り 0%%）",
		ko:   "%s · %s 소진됨 (0%% 남음)",
	},
	"%s · %s used %.0f%% (%.0f%% left)": {
		zhTW: "%s · %s 已用 %.0f%%（剩餘 %.0f%%）",
		ja:   "%s · %s 使用 %.0f%%（残り %.0f%%）",
		ko:   "%s · %s %.0f%% 사용 (%.0f%% 남음)",
	},
	"%s%% left · %s%% used": {
		zhTW: "剩餘 %s%% · 已用 %s%%",
		ja:   "残り %s%% · 使用 %s%%",
		ko:   "%s%% 남음 · %s%% 사용",
	},
	"%s%% used · %s%% left": {
		zhTW: "已用 %s%% · 剩餘 %s%%",
		ja:   "使用 %s%% · 残り %s%%",
		ko:   "%s%% 사용 · %s%% 남음",
	},
	"%sd ago": {
		zhTW: "%sd前",
		ja:   "%s日前",
		ko:   "%s일 전",
	},
	"%sh ago": {
		zhTW: "%sh前",
		ja:   "%s時間前",
		ko:   "%s시간 전",
	},
	"%sm ago": {
		zhTW: "%sm前",
		ja:   "%s分前",
		ko:   "%s분 전",
	},
	"+": {
		zhTW: "贈",
		ja:   "+",
		ko:   "+",
	},
	"100% (solid)": {
		zhTW: "100%（深沉）",
		ja:   "100%（不透明）",
		ko:   "100% (불투명)",
	},
	"127.0.0.1:%d · reconnecting…": {
		zhTW: "127.0.0.1:%d · 正在自動重新連線…",
		ja:   "127.0.0.1:%d · 再接続中…",
		ko:   "127.0.0.1:%d · 다시 연결 중…",
	},
	"45% (very light)": {
		zhTW: "45%（極透）",
		ja:   "45%（高透過）",
		ko:   "45% (매우 투명)",
	},
	"65% (light)": {
		zhTW: "65%（通透）",
		ja:   "65%（半透明）",
		ko:   "65% (반투명)",
	},
	"85% (recommended)": {
		zhTW: "85%（推薦）",
		ja:   "85%（推奨）",
		ko:   "85% (권장)",
	},
	"Account list follows Magpie": {
		zhTW: "帳號顯示與排序跟隨 Magpie",
		ja:   "アカウント表示・順序を Magpie に同期",
		ko:   "계정 목록 Magpie 설정 따름",
	},
	"Accounts & order": {
		zhTW: "帳號顯示與排序",
		ja:   "アカウント表示・順序",
		ko:   "계정 표시 및 순서",
	},
	"All": {
		zhTW: "全部",
		ja:   "すべて",
		ko:   "전체",
	},
	"All providers": {
		zhTW: "全部服務商",
		ja:   "すべてのプロバイダー",
		ko:   "모든 프로바이더",
	},
	"Always show": {
		zhTW: "始終顯示",
		ja:   "常に表示",
		ko:   "항상 표시",
	},
	"Arrow keys select a day": {
		zhTW: "方向鍵選擇日期",
		ja:   "矢印キーで日付を選択",
		ko:   "방향키로 날짜 선택",
	},
	"Banked resets: %d": {
		zhTW: "可用重置卡：%d 張",
		ja:   "保有リセット枠：%d 回",
		ko:   "남은 초기화 횟수: %d회",
	},
	"Bar colors": {
		zhTW: "進度條配色",
		ja:   "バーの配色",
		ko:   "진행률 바 색상",
	},
	"Bonus": {
		zhTW: "贈額",
		ja:   "ボーナス",
		ko:   "보너스",
	},
	"Bottom": {
		zhTW: "底部",
		ja:   "下",
		ko:   "하단",
	},
	"Bottom left": {
		zhTW: "左下",
		ja:   "左下",
		ko:   "좌측 하단",
	},
	"Bottom right": {
		zhTW: "右下",
		ja:   "右下",
		ko:   "우측 하단",
	},
	"Burning fast · out in %s": {
		zhTW: "超速 · 預計 %s 耗盡",
		ja:   "ペース超過 · 約 %s で枯渇",
		ko:   "빠른 소진 · %s 후 소진 예상",
	},
	"Burning fast · runs out early": {
		zhTW: "消耗偏快 · 預計提前耗盡",
		ja:   "ペース超過 · 早期枯渇の見込み",
		ko:   "빠른 소진 · 조기 소진 예상",
	},
	"Click card to retry": {
		zhTW: "點選卡片重試",
		ja:   "カードをクリックして再試行",
		ko:   "카드를 클릭하여 다시 시도",
	},
	"Click for countdown": {
		zhTW: "按一下切換為倒數計時",
		ja:   "クリックでカウントダウン表示",
		ko:   "클릭하여 카운트다운으로 전환",
	},
	"Click for exact time": {
		zhTW: "按一下切換為絕對時刻",
		ja:   "クリックで時刻表示",
		ko:   "클릭하여 정확한 시각으로 전환",
	},
	"Click to refresh now": {
		zhTW: "按一下立即重新整理",
		ja:   "クリックして今すぐ更新",
		ko:   "클릭하여 지금 새로고침",
	},
	"Close (Esc)": {
		zhTW: "關閉（Esc）",
		ja:   "閉じる (Esc)",
		ko:   "닫기 (Esc)",
	},
	"Could not read quota": {
		zhTW: "無法讀取額度",
		ja:   "クォータを読み取れません",
		ko:   "할당량을 읽을 수 없음",
	},
	"Could not read quota · ": {
		zhTW: "無法讀取額度 · ",
		ja:   "クォータ読み取り不可 · ",
		ko:   "할당량 읽기 실패 · ",
	},
	"Could not read · Unknown": {
		zhTW: "無法讀取額度 · 未知",
		ja:   "読み取り不可 · 不明",
		ko:   "읽기 실패 · 알 수 없음",
	},
	"Cr": {
		zhTW: "點數",
		ja:   "Cr",
		ko:   "Cr",
	},
	"Credit package expires before reset": {
		zhTW: "點數包早於重置時間過期",
		ja:   "クレジットパックはリセット前に失効します",
		ko:   "크레딧 패키지가 초기화 전에 만료됨",
	},
	"Credits": {
		zhTW: "點數",
		ja:   "クレジット",
		ko:   "크레딧",
	},
	"Current cycle dates and reset times for each subscription": {
		zhTW: "各訂閱目前週期涵蓋的日期與重置時間",
		ja:   "各サブスクリプションの現在サイクル期間とリセット時刻",
		ko:   "각 구독의 현재 주기 기간 및 초기화 시각",
	},
	"Dashed: stale": {
		zhTW: "虛線為過時資料",
		ja:   "破線：古いデータ",
		ko:   "점선: 오래된 데이터",
	},
	"Depleted": {
		zhTW: "已耗盡",
		ja:   "枯渇",
		ko:   "소진됨",
	},
	"Display position": {
		zhTW: "顯示位置",
		ja:   "表示位置",
		ko:   "표시 위치",
	},
	"Edge notch": {
		zhTW: "貼邊 Notch",
		ja:   "エッジ Notch",
		ko:   "엣지 Notch",
	},
	"Edge notch options": {
		zhTW: "貼邊 Notch 選項",
		ja:   "エッジ Notch オプション",
		ko:   "엣지 Notch 옵션",
	},
	"Est. %.0f%% left at reset": {
		zhTW: "預計重置時剩 %.0f%%",
		ja:   "リセット時残量 約 %.0f%%",
		ko:   "초기화 시 약 %.0f%% 남을 예정",
	},
	"Est. out %d/%d %s": {
		zhTW: "預計 %d/%d %s 耗盡",
		ja:   "%d/%d %s 頃に枯渇見込み",
		ko:   "%d/%d %s경 소진 예상",
	},
	"Est. out today %s": {
		zhTW: "預計今天 %s 耗盡",
		ja:   "本日 %s 頃に枯渇見込み",
		ko:   "오늘 %s경 소진 예상",
	},
	"Est. runs out": {
		zhTW: "預計耗盡",
		ja:   "枯渇見込み",
		ko:   "소진 예상",
	},
	"Est. runs out before reset": {
		zhTW: "預計重置前用完",
		ja:   "リセット前に枯渇見込み",
		ko:   "초기화 전 소진 예상",
	},
	"Ex": {
		zhTW: "贈",
		ja:   "Ex",
		ko:   "Ex",
	},
	"Extra credits": {
		zhTW: "加贈點數",
		ja:   "追加クレジット",
		ko:   "추가 크레딧",
	},
	"Faded part has passed; color marks the provider": {
		zhTW: "淺色為已過去，顏色區分服務商",
		ja:   "薄い部分は経過済み・プロバイダー別に色分け",
		ko:   "흐린 부분은 경과됨 · 프로바이더별 색상 구분",
	},
	"Free HUD": {
		zhTW: "自由 HUD",
		ja:   "フリー HUD",
		ko:   "자유 HUD",
	},
	"Free models": {
		zhTW: "免費額度",
		ja:   "無料モデル",
		ko:   "무료 모델",
	},
	"Free usage": {
		zhTW: "贈送",
		ja:   "無料枠",
		ko:   "무료 사용량",
	},
	"Glass (pace bars)": {
		zhTW: "玻璃卡片（步調進度條）",
		ja:   "ガラスカード（ペースバー）",
		ko:   "글래스 카드 (페이스 바)",
	},
	"HUD position": {
		zhTW: "懸浮窗位置",
		ja:   "HUD の位置",
		ko:   "HUD 위치",
	},
	"HUD style": {
		zhTW: "懸浮窗樣式",
		ja:   "HUD スタイル",
		ko:   "HUD 스타일",
	},
	"Hide \"%s\"": {
		zhTW: "隱藏「%s」",
		ja:   "「%s」を非表示",
		ko:   "\"%s\" 숨기기",
	},
	"Hide (tray only)": {
		zhTW: "隱藏（僅系統匣）",
		ja:   "非表示（トレイのみ）",
		ko:   "숨김 (트레이만)",
	},
	"Hide HUD": {
		zhTW: "隱藏懸浮窗",
		ja:   "HUD を隠す",
		ko:   "HUD 숨기기",
	},
	"Hide details": {
		zhTW: "收合詳情",
		ja:   "詳細を閉じる",
		ko:   "상세 접기",
	},
	"Hide to tray": {
		zhTW: "隱藏到系統匣",
		ja:   "トレイに隠す",
		ko:   "트레이로 숨기기",
	},
	"Jump to today (T)": {
		zhTW: "回到今天（T）",
		ja:   "今日へ移動 (T)",
		ko:   "오늘로 이동 (T)",
	},
	"Last routed ": {
		zhTW: "最近路由 ",
		ja:   "最終ルーティング ",
		ko:   "최근 라우팅 ",
	},
	"Left": {
		zhTW: "左側",
		ja:   "左",
		ko:   "좌측",
	},
	"Lock": {
		zhTW: "鎖",
		ja:   "固定",
		ko:   "고정",
	},
	"Lock position": {
		zhTW: "鎖定位置",
		ja:   "位置をロック",
		ko:   "위치 잠금",
	},
	"Magpie Perch": {
		zhTW: "棲木 · Magpie Perch",
		ja:   "Magpie Perch",
		ko:   "Magpie Perch",
	},
	"Magpie is not running": {
		zhTW: "Magpie 未執行",
		ja:   "Magpie が起動していません",
		ko:   "Magpie가 실행되고 있지 않음",
	},
	"Manual changes from the HUD or tray turn this off": {
		zhTW: "在 HUD 或系統匣手動調整會自動關閉",
		ja:   "HUD やトレイで手動変更すると自動的にオフになります",
		ko:   "HUD나 트레이에서 수동 변경하면 자동으로 꺼집니다",
	},
	"Monthly": {
		zhTW: "月度",
		ja:   "月間",
		ko:   "월간",
	},
	"Most recently routed account": {
		zhTW: "最近路由帳號",
		ja:   "直近でルーティングされたアカウント",
		ko:   "가장 최근 라우팅된 계정",
	},
	"Move down": {
		zhTW: "下移",
		ja:   "下へ移動",
		ko:   "아래로 이동",
	},
	"Move up": {
		zhTW: "上移",
		ja:   "上へ移動",
		ko:   "위로 이동",
	},
	"Next month (PageDown)": {
		zhTW: "下個月（PageDown）",
		ja:   "翌月 (PageDown)",
		ko:   "다음 달 (PageDown)",
	},
	"Next reset after this day: %s, %s": {
		zhTW: "之後最近的重置：%s，%s",
		ja:   "この日以降の次のリセット：%s、%s",
		ko:   "이후 가장 가까운 초기화: %s, %s",
	},
	"Next reset · ": {
		zhTW: "下次重置 · ",
		ja:   "次回リセット · ",
		ko:   "다음 초기화 · ",
	},
	"No current cycle covers this day": {
		zhTW: "這一天不在任何目前週期內",
		ja:   "この日に該当する現在のサイクルはありません",
		ko:   "이 날짜에 해당하는 현재 주기가 없습니다",
	},
	"No current cycles in this month": {
		zhTW: "本月沒有目前週期",
		ja:   "今月に現在のサイクルはありません",
		ko:   "이번 달에 현재 주기가 없습니다",
	},
	"No cycles on this day with the current filter": {
		zhTW: "目前篩選下這一天沒有週期",
		ja:   "現在のフィルター条件ではこの日にサイクルがありません",
		ko:   "현재 필터 조건에 해당하는 주기가 없습니다",
	},
	"No quota": {
		zhTW: "暫無額度",
		ja:   "クォータなし",
		ko:   "할당량 없음",
	},
	"No quota accounts to show": {
		zhTW: "暫無可顯示的額度帳號",
		ja:   "表示できるアカウントがありません",
		ko:   "표시할 계정이 없습니다",
	},
	"No usage windows": {
		zhTW: "暫無用量視窗",
		ja:   "使用量ウィンドウなし",
		ko:   "사용량 윈도우 없음",
	},
	"Notch edge": {
		zhTW: "Notch 貼邊位置",
		ja:   "Notch の配置辺",
		ko:   "Notch 부착 위치",
	},
	"Notch visibility": {
		zhTW: "Notch 顯示方式",
		ja:   "Notch の表示方法",
		ko:   "Notch 표시 방식",
	},
	"Numbers (micro meters)": {
		zhTW: "極簡微儀表（超緊湊）",
		ja:   "ミニマル数値（超コンパクト）",
		ko:   "미니멀 수치 (초슬림)",
	},
	"Offline": {
		zhTW: "未連線",
		ja:   "オフライン",
		ko:   "오프라인",
	},
	"On pace · +%.0f%% reserve": {
		zhTW: "穩健 · 餘量 +%.0f%%",
		ja:   "順調 · 余裕 +%.0f%%",
		ko:   "안정 · 여유 +%.0f%%",
	},
	"On pace · lasts until reset": {
		zhTW: "節奏平穩 · 可持續至重置",
		ja:   "順調 · リセットまで持続可能",
		ko:   "안정 · 초기화까지 충분",
	},
	"On track": {
		zhTW: "正常",
		ja:   "順調",
		ko:   "정상",
	},
	"Opacity": {
		zhTW: "透明度",
		ja:   "不透明度",
		ko:   "불투명도",
	},
	"Oth": {
		zhTW: "其他",
		ja:   "他",
		ko:   "기타",
	},
	"Other models": {
		zhTW: "其他模型",
		ja:   "その他モデル",
		ko:   "기타 모델",
	},
	"Out in %s": {
		zhTW: "預計 %s 耗盡",
		ja:   "約 %s で枯渇",
		ko:   "%s 후 소진",
	},
	"Perch": {
		zhTW: "棲木",
		ja:   "Perch",
		ko:   "Perch",
	},
	"Perch · %d accounts online": {
		zhTW: "棲木 · %d 個帳號連線中",
		ja:   "Perch · %d アカウント稼働中",
		ko:   "Perch · %d개 계정 연결됨",
	},
	"Perch · %s %s %.0f%% left": {
		zhTW: "棲木 · %s %s 剩 %.0f%%",
		ja:   "Perch · %s %s 残 %.0f%%",
		ko:   "Perch · %s %s %.0f%% 남음",
	},
	"Perch · Connecting to Magpie…": {
		zhTW: "棲木 · 正在連線 Magpie…",
		ja:   "Perch · Magpie に接続中…",
		ko:   "Perch · Magpie에 연결 중…",
	},
	"Perch · Magpie is not running": {
		zhTW: "棲木 · Magpie 未執行",
		ja:   "Perch · Magpie が起動していません",
		ko:   "Perch · Magpie 미실행",
	},
	"Perch · Quota": {
		zhTW: "棲木 · Perch",
		ja:   "Perch · クォータ",
		ko:   "Perch · 할당량",
	},
	"Perch · Quota alert": {
		zhTW: "棲木 · 額度提醒",
		ja:   "Perch · クォータ警告",
		ko:   "Perch · 할당량 알림",
	},
	"Perch · Quota exhausted": {
		zhTW: "棲木 · 額度用盡",
		ja:   "Perch · クォータ枯渇",
		ko:   "Perch · 할당량 소진",
	},
	"Perch · Reset calendar": {
		zhTW: "棲木 · 週期日曆",
		ja:   "Perch · リセットカレンダー",
		ko:   "Perch · 초기화 캘린더",
	},
	"Previous month (PageUp)": {
		zhTW: "上個月（PageUp）",
		ja:   "前月 (PageUp)",
		ko:   "이전 달 (PageUp)",
	},
	"Prio": {
		zhTW: "優先",
		ja:   "優先",
		ko:   "우선",
	},
	"Projected to run out early · resets in ": {
		zhTW: "依目前速度預計提前耗盡 · 原重置 ",
		ja:   "現在のペースで早期枯渇の見込み · リセットまで ",
		ko:   "현재 속도로 조기 소진 예상 · 원래 초기화 ",
	},
	"Provider brand color": {
		zhTW: "服務商品牌色",
		ja:   "プロバイダーのブランドカラー",
		ko:   "프로바이더 브랜드 색상",
	},
	"Quit": {
		zhTW: "結束",
		ja:   "終了",
		ko:   "종료",
	},
	"Quota available · %.0f%%": {
		zhTW: "額度可用 · %.0f%%",
		ja:   "利用可能 · %.0f%%",
		ko:   "할당량 사용 가능 · %.0f%%",
	},
	"Reading ": {
		zhTW: "資料於 ",
		ja:   "取得 ",
		ko:   "기준 ",
	},
	"Recenter": {
		zhTW: "重新置中",
		ja:   "中央に戻す",
		ko:   "가운데로 복원",
	},
	"Refresh failed: ": {
		zhTW: "重新整理失敗：",
		ja:   "更新失敗：",
		ko:   "새로고침 실패: ",
	},
	"Refresh now": {
		zhTW: "立即重新整理",
		ja:   "今すぐ更新",
		ko:   "지금 새로고침",
	},
	"Refreshing…": {
		zhTW: "正在重新整理…",
		ja:   "更新中…",
		ko:   "새로고침 중…",
	},
	"Reset": {
		zhTW: "重置",
		ja:   "リセット",
		ko:   "초기화",
	},
	"Reset account order": {
		zhTW: "重設帳號順序",
		ja:   "アカウント順をリセット",
		ko:   "계정 순서 초기화",
	},
	"Reset calendar": {
		zhTW: "週期日曆",
		ja:   "リセットカレンダー",
		ko:   "초기화 캘린더",
	},
	"Reset calendar…": {
		zhTW: "週期日曆…",
		ja:   "リセットカレンダー…",
		ko:   "초기화 캘린더…",
	},
	"Reset filters": {
		zhTW: "恢復預設篩選",
		ja:   "フィルターをリセット",
		ko:   "필터 초기화",
	},
	"Reset · unread": {
		zhTW: "已重置 · 待重讀",
		ja:   "リセット済み · 未取得",
		ko:   "초기화됨 · 미조회",
	},
	"Resets ": {
		zhTW: "重置 ",
		ja:   "リセット ",
		ko:   "초기화 ",
	},
	"Resets %s": {
		zhTW: "%s 重置",
		ja:   "%s にリセット",
		ko:   "%s 초기화",
	},
	"Resets %s %s": {
		zhTW: "%s %s 重置",
		ja:   "%s %s にリセット",
		ko:   "%s %s 초기화",
	},
	"Resets at %s": {
		zhTW: "%s 重置",
		ja:   "%s にリセット",
		ko:   "%s 초기화",
	},
	"Resets in %d min": {
		zhTW: "%d 分鐘後重置",
		ja:   "%d 分後にリセット",
		ko:   "%d분 후 초기화",
	},
	"Resets soon": {
		zhTW: "即將重置",
		ja:   "まもなくリセット",
		ko:   "곧 초기화",
	},
	"Resetting…": {
		zhTW: "正在重置…",
		ja:   "リセット中…",
		ko:   "초기화 중…",
	},
	"Restart": {
		zhTW: "重新啟動",
		ja:   "再起動",
		ko:   "다시 시작",
	},
	"Right": {
		zhTW: "右側",
		ja:   "右",
		ko:   "우측",
	},
	"Rings (Magpie style)": {
		zhTW: "緊湊圓環（Magpie 風格）",
		ja:   "コンパクトリング（Magpie 風）",
		ko:   "컴팩트 링 (Magpie 스타일)",
	},
	"Running out": {
		zhTW: "將耗盡",
		ja:   "枯渇寸前",
		ko:   "소진 임박",
	},
	"Select a day": {
		zhTW: "選擇日期",
		ja:   "日付を選択",
		ko:   "날짜 선택",
	},
	"Settings…": {
		zhTW: "設定…",
		ja:   "設定…",
		ko:   "설정…",
	},
	"Show 5-hour cycles": {
		zhTW: "顯示 5 小時週期",
		ja:   "5時間サイクルを表示",
		ko:   "5시간 주기 표시",
	},
	"Show 5-hour cycles in the month grid. The day details always list that day's 5-hour windows.": {
		zhTW: "在月曆網格中顯示 5 小時週期；右側明細始終列出當天的 5 小時視窗",
		ja:   "月間グリッドに5時間サイクルを表示します（右側の詳細には常に表示されます）",
		ko:   "월간 격자에 5시간 주기를 표시합니다. 오른쪽 상세 목록에는 항상 표시됩니다.",
	},
	"Show HUD": {
		zhTW: "顯示懸浮窗",
		ja:   "HUD を表示",
		ko:   "HUD 표시",
	},
	"Show all accounts": {
		zhTW: "顯示全部帳號",
		ja:   "すべてのアカウントを表示",
		ko:   "모든 계정 표시",
	},
	"Show details": {
		zhTW: "展開詳情",
		ja:   "詳細を展開",
		ko:   "상세 펼치기",
	},
	"Show on hover": {
		zhTW: "游標移至時顯示",
		ja:   "ホバー時に表示",
		ko:   "마우스를 올리면 표시",
	},
	"Show remaining %": {
		zhTW: "切換為剩餘比例",
		ja:   "残り割合を表示",
		ko:   "남은 비율 표시",
	},
	"Show reset time as clock time": {
		zhTW: "重置時間顯示為具體時刻",
		ja:   "リセット時刻を時計表示にする",
		ko:   "초기화 시간을 정확한 시각으로 표시",
	},
	"Show used %": {
		zhTW: "切換為已用比例",
		ja:   "使用割合を表示",
		ko:   "사용 비율 표시",
	},
	"Sign-in expired": {
		zhTW: "登入已過期",
		ja:   "ログイン期限切れ",
		ko:   "로그인 만료됨",
	},
	"Sign-in expires in %s": {
		zhTW: "登入 %s 後過期",
		ja:   "ログインは %s 後に期限切れ",
		ko:   "로그인 %s 후 만료",
	},
	"Sort by tightest quota": {
		zhTW: "依額度緊張程度排序",
		ja:   "残量が厳しい順に並べ替え",
		ko:   "할당량이 부족한 순으로 정렬",
	},
	"Sorted by reset time": {
		zhTW: "依重置時間排序",
		ja:   "リセット時刻順",
		ko:   "초기화 시각순",
	},
	"Stale": {
		zhTW: "過時",
		ja:   "古い",
		ko:   "오래됨",
	},
	"Stale · ": {
		zhTW: "舊資料 · ",
		ja:   "古いデータ · ",
		ko:   "오래된 데이터 · ",
	},
	"Stale, no forecast": {
		zhTW: "資料過時，不預測",
		ja:   "古いデータのため予測なし",
		ko:   "오래된 데이터, 예측 불가",
	},
	"Stale·": {
		zhTW: "舊·",
		ja:   "旧·",
		ko:   "이전·",
	},
	"Start Magpie to see each subscription's current cycles": {
		zhTW: "啟動 Magpie 後，這裡會顯示各訂閱的目前週期",
		ja:   "Magpie を起動すると各サブスクリプションの現在サイクルが表示されます",
		ko:   "Magpie를 실행하면 각 구독의 현재 주기가 표시됩니다",
	},
	"Start unknown": {
		zhTW: "起點未知",
		ja:   "開始時刻不明",
		ko:   "시작 시각 알 수 없음",
	},
	"Starts %s %s": {
		zhTW: "始於 %s %s",
		ja:   "開始 %s %s",
		ko:   "시작 %s %s",
	},
	"Surplus": {
		zhTW: "寬裕",
		ja:   "余裕",
		ko:   "여유",
	},
	"Surplus +%.0f%% · use before reset": {
		zhTW: "寬裕 +%.0f%% · 臨重置可放心用",
		ja:   "余裕 +%.0f%% · リセット前に活用可",
		ko:   "여유 +%.0f%% · 초기화 전 여유롭게 사용",
	},
	"Sync…": {
		zhTW: "更新中",
		ja:   "更新中",
		ko:   "동기화…",
	},
	"Tabs (single account)": {
		zhTW: "單帳號卡（頂部 Tab）",
		ja:   "単一アカウントタブ",
		ko:   "단일 계정 탭",
	},
	"Taskbar left": {
		zhTW: "工作列左側",
		ja:   "タスクバー左",
		ko:   "작업 표시줄 좌측",
	},
	"Taskbar right": {
		zhTW: "工作列右側",
		ja:   "タスクバー右",
		ko:   "작업 표시줄 우측",
	},
	"The calendar only shows cycles in progress that have a reset time. Switch months to see cycles that cross into another month.": {
		zhTW: "日曆只顯示正在進行且帶有重置時間的額度週期。切換到其他月份可檢視跨月週期。",
		ja:   "リセット時刻のある進行中のサイクルのみ表示されます。月を切り替えると月をまたぐサイクルも確認できます。",
		ko:   "초기화 시각이 있는 진행 중인 주기만 표시됩니다. 다른 달로 이동하면 월을 걸친 주기를 볼 수 있습니다.",
	},
	"Tight": {
		zhTW: "偏快",
		ja:   "やや早い",
		ko:   "빠름",
	},
	"Tight · ~%.0f%% at reset": {
		zhTW: "偏快 · 重置時約 %.0f%%",
		ja:   "やや早い · リセット時 約 %.0f%%",
		ko:   "빠름 · 초기화 시 약 %.0f%%",
	},
	"Tight · ~%.0f%% by reset": {
		zhTW: "偏快 · 預計重置時 %.0f%%",
		ja:   "やや早い · リセット時 約 %.0f%%",
		ko:   "빠름 · 초기화 시 약 %.0f%%",
	},
	"Tight, running out, depleted": {
		zhTW: "偏快、將耗盡、已耗盡",
		ja:   "やや早い・枯渇寸前・枯渇",
		ko:   "빠름 · 소진 임박 · 소진됨",
	},
	"Today": {
		zhTW: "今天",
		ja:   "今日",
		ko:   "오늘",
	},
	"Today ": {
		zhTW: "今天 ",
		ja:   "今日 ",
		ko:   "오늘 ",
	},
	"Toggle priority sort vs default order": {
		zhTW: "按一下切換：依緊迫度優先排序 / 預設順序",
		ja:   "クリックで切替：緊急度順 / デフォルト順",
		ko:   "클릭하여 전환: 긴급도순 / 기본 순서",
	},
	"Toggle remaining / used %": {
		zhTW: "按一下切換剩餘/已用比例",
		ja:   "クリックで残り／使用割合を切替",
		ko:   "클릭하여 남은/사용 비율 전환",
	},
	"Tom ": {
		zhTW: "明 ",
		ja:   "明日 ",
		ko:   "내일 ",
	},
	"Tomorrow ": {
		zhTW: "明天 ",
		ja:   "明日 ",
		ko:   "내일 ",
	},
	"Top": {
		zhTW: "頂部",
		ja:   "上",
		ko:   "상단",
	},
	"Top left": {
		zhTW: "左上",
		ja:   "左上",
		ko:   "좌측 상단",
	},
	"Top right": {
		zhTW: "右上",
		ja:   "右上",
		ko:   "우측 상단",
	},
	"Total credits": {
		zhTW: "總點數",
		ja:   "合計クレジット",
		ko:   "총 크레딧",
	},
	"Undock to free HUD": {
		zhTW: "取消貼邊，改回自由 HUD",
		ja:   "ドック解除してフリー HUD に戻す",
		ko:   "도킹 해제하고 자유 HUD로 돌아가기",
	},
	"Unified teal": {
		zhTW: "統一青色",
		ja:   "統一ティール",
		ko:   "단일 청록색",
	},
	"Unknown": {
		zhTW: "未知",
		ja:   "不明",
		ko:   "알 수 없음",
	},
	"Updated ": {
		zhTW: "更新於 ",
		ja:   "更新 ",
		ko:   "업데이트 ",
	},
	"Updated just now": {
		zhTW: "剛剛更新",
		ja:   "たった今更新",
		ko:   "방금 업데이트됨",
	},
	"Used": {
		zhTW: "已用",
		ja:   "使用",
		ko:   "사용",
	},
	"Window reset passed; not read since": {
		zhTW: "視窗已過重置時間，尚未重新讀取",
		ja:   "リセット時刻を過ぎています（未再取得）",
		ko:   "초기화 시각이 지났으나 아직 다시 읽지 않음",
	},
	"Window usage": {
		zhTW: "視窗用量",
		ja:   "ウィンドウ使用量",
		ko:   "윈도우 사용량",
	},
	"est. ~$%.2f": {
		zhTW: "估算 ~$%.2f",
		ja:   "推定 ~$%.2f",
		ko:   "추정 ~$%.2f",
	},
	"expiring": {
		zhTW: "即將過期",
		ja:   "まもなく失効",
		ko:   "곧 만료",
	},
	"in %s": {
		zhTW: "%s 後",
		ja:   "%s 後",
		ko:   "%s 후",
	},
	"just now": {
		zhTW: "剛剛",
		ja:   "たった今",
		ko:   "방금",
	},
	"mo": {
		zhTW: "月",
		ja:   "月",
		ko:   "월",
	},
	"resets soon": {
		zhTW: "即將重置",
		ja:   "まもなくリセット",
		ko:   "곧 초기화",
	},
	"↻ ": {
		zhTW: "重置 ",
		ja:   "↻ ",
		ko:   "↻ ",
	},
	"∞ Unlimited": {
		zhTW: "∞ 無限額",
		ja:   "∞ 無制限",
		ko:   "∞ 무제한",
	},
}
