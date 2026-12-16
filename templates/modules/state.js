export const state = {
    token: null,
    userId: null,
    ws: null,
    activeTargetId: null,
    activeTargetName: null,
    currentTab: 'chats',
    currentLang: 'en',
    currentThemeIndex: 0,
    currentThemeMode: 'light',
    shownMessages: new Set(),
    publicKeys: {},
    pendingMessages: {},
    userCache: new Map(),
    pendingReadQueue: new Map(),
    shownKeyExchanges: new Set(),
    wsReconnectTimer: null,
    wsReconnectAttempts: 0,
    chatSearchMatches: [],
    chatSearchActiveIndex: -1,
    allUsersList: [],
    typingTimer: null,
    isTyping: false,
    peerTypingTimer: null,
    replyingTo: null,
    messagesMap: new Map(),
    onlineStatuses: new Map(),
    groups: [],                    // список групп пользователя
    activeGroupId: null,           // ID открытой группы
    activeGroupName: null,         // имя открытой группы
    groupMessagesMap: new Map(),   // group_id -> Map(msg_id -> msg)
    groupTypingUsers: new Map(),   // group_id -> Map(user_id -> timer)
};

export const constants = {
    WS_MAX_RECONNECT: 10,
    WS_RECONNECT_BASE_DELAY: 1000,
    WS_RECONNECT_MAX_DELAY: 30000,
    TYPING_TIMEOUT: 2500,
    SWIPE_THRESHOLD: 70,
    MIN_HORIZONTAL_RATIO: 1.5,
    GROUP_TYPING_TIMEOUT: 3000,
};

export const AVATAR_COLORS = [
    "#FF6B6B", "#4ECDC4", "#45B7D1", "#FFA07A", "#98D8C8", 
    "#F7B731", "#A8E6CF", "#FF8B94", "#B39DDB", "#81C784", 
    "#FFD54F", "#4DB6AC", "#FF8A65", "#BA68C8", "#64B5F6", 
    "#AED581", "#FFB74D", "#F06292", "#7986CB", "#4DD0E1"
];

export const THEMES = [
    {
        name: "Ocean Blue",
        wallpaper: "linear-gradient(135deg, #667eea 0%, #764ba2 100%)",
        wallpaperDark: "linear-gradient(135deg, #10243a 0%, #1b3150 100%)",
        accent: "#4A90E2", accentHover: "#357ABD",
        accentDark: "#73B5F5", accentHoverDark: "#91C7FA",
        bubbleMe: "#D6EAF8", bubbleMeDark: "#244B70",
        surfaceLight: { main: "#eef4ff", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f3f7fc", border: "#e5ebf3" },
        surfaceDark: { main: "#0B1521", container: "#132235", header: "#172A3E", input: "#1A3047", hover: "#213B55", border: "#263B50" }
    },
    {
        name: "Forest",
        wallpaper: "linear-gradient(135deg, #134E5E 0%, #71B280 100%)",
        wallpaperDark: "linear-gradient(135deg, #0b2b21 0%, #174332 100%)",
        accent: "#27AE60", accentHover: "#229954",
        accentDark: "#58D18B", accentHoverDark: "#79DDA3",
        bubbleMe: "#D5F5E3", bubbleMeDark: "#1F5A43",
        surfaceLight: { main: "#eefaf3", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f2faf5", border: "#e2eee7" },
        surfaceDark: { main: "#0A1712", container: "#14271F", header: "#193126", input: "#1C372B", hover: "#254638", border: "#284638" }
    },
    {
        name: "Sunset",
        wallpaper: "linear-gradient(135deg, #FF6B6B 0%, #FFA500 50%, #FFE66D 100%)",
        wallpaperDark: "linear-gradient(135deg, #51251b 0%, #63401f 55%, #3b2e19 100%)",
        accent: "#E67E22", accentHover: "#D35400",
        accentDark: "#FFB36B", accentHoverDark: "#FFC58D",
        bubbleMe: "#FDEBD0", bubbleMeDark: "#69401F",
        surfaceLight: { main: "#fff5ec", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#fff8f2", border: "#f2e8de" },
        surfaceDark: { main: "#1A120E", container: "#2A1D16", header: "#38261B", input: "#3D2B1E", hover: "#4C3828", border: "#513A28" }
    },
    {
        name: "Night Sky",
        wallpaper: "linear-gradient(135deg, #2C3E50 0%, #4CA1AF 100%)",
        wallpaperDark: "linear-gradient(135deg, #0b1d2b 0%, #153b4c 55%, #1b4058 100%)",
        accent: "#3498DB", accentHover: "#2980B9",
        accentDark: "#70C5F2", accentHoverDark: "#94D7F8",
        bubbleMe: "#AED6F1", bubbleMeDark: "#214B6D",
        surfaceLight: { main: "#edf5fb", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f2f8fc", border: "#e1edf4" },
        surfaceDark: { main: "#0A1621", container: "#142634", header: "#1A3344", input: "#1D3A4D", hover: "#264A5F", border: "#294558" }
    },
    {
        name: "Rose Gold",
        wallpaper: "linear-gradient(135deg, #E8B4B8 0%, #D4A5A5 50%, #C89696 100%)",
        wallpaperDark: "linear-gradient(135deg, #321c29 0%, #482630 55%, #3c2029 100%)",
        accent: "#C0392B", accentHover: "#A93226",
        accentDark: "#F08D9C", accentHoverDark: "#F4A8B3",
        bubbleMe: "#FADBD8", bubbleMeDark: "#63313F",
        surfaceLight: { main: "#fef0f1", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#fff6f6", border: "#f1e4e6" },
        surfaceDark: { main: "#1A1015", container: "#2A1A21", header: "#37232C", input: "#3B2730", hover: "#4B323D", border: "#513642" }
    },
    {
        name: "Mint",
        wallpaper: "linear-gradient(135deg, #A8E6CF 0%, #DCEDC1 50%, #FFD3B6 100%)",
        wallpaperDark: "linear-gradient(135deg, #102c26 0%, #1b4639 55%, #2c4030 100%)",
        accent: "#16A085", accentHover: "#138D75",
        accentDark: "#5BD4B7", accentHoverDark: "#7CE3CB",
        bubbleMe: "#D1F2EB", bubbleMeDark: "#1E5B4D",
        surfaceLight: { main: "#eefaf6", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f2fbf8", border: "#e1eee9" },
        surfaceDark: { main: "#0B1714", container: "#152720", header: "#1D352D", input: "#203D32", hover: "#2A4D40", border: "#2B493D" }
    },
    {
        name: "Purple Haze",
        wallpaper: "linear-gradient(135deg, #8E2DE2 0%, #4A00E0 100%)",
        wallpaperDark: "linear-gradient(135deg, #21113b 0%, #321b55 55%, #1c1434 100%)",
        accent: "#8E44AD", accentHover: "#7D3C98",
        accentDark: "#C39AF0", accentHoverDark: "#D2B1F7",
        bubbleMe: "#E8DAEF", bubbleMeDark: "#543275",
        surfaceLight: { main: "#f5f0fc", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f8f4fd", border: "#ebe4f2" },
        surfaceDark: { main: "#140E20", container: "#211832", header: "#2D2144", input: "#35264F", hover: "#453260", border: "#4A3762" }
    },
    {
        name: "Classic",
        wallpaper: "linear-gradient(135deg, #ECE9E6 0%, #FFFFFF 100%)",
        wallpaperDark: "linear-gradient(135deg, #111b29 0%, #26384a 100%)",
        accent: "#007BFF", accentHover: "#0056B3",
        accentDark: "#75B8FF", accentHoverDark: "#95CAFF",
        bubbleMe: "#D9FDD3", bubbleMeDark: "#274C70",
        surfaceLight: { main: "#f8f9fa", container: "#ffffff", header: "#ffffff", input: "#ffffff", hover: "#f4f6f8", border: "#e8edf2" },
        surfaceDark: { main: "#101923", container: "#1A2836", header: "#263747", input: "#2B3D50", hover: "#354B60", border: "#3B4D60" }
    }
];

window.publicKeys = state.publicKeys;

// 🆕 Функции для работы с unreadCount в localStorage
export function saveUnreadCounts() {
    const unreadMap = {};
    state.userCache.forEach((data, uid) => {
        if (data.unreadCount > 0) {
            unreadMap[uid] = data.unreadCount;
        }
    });
    try {
        localStorage.setItem(`unreadCounts_${state.userId}`, JSON.stringify(unreadMap));
    } catch (e) {
        console.error('Failed to save unread counts:', e);
    }
}

export function loadUnreadCounts() {
    try {
        const saved = localStorage.getItem(`unreadCounts_${state.userId}`);
        if (!saved) return;
        const unreadMap = JSON.parse(saved);
        for (const [uid, count] of Object.entries(unreadMap)) {
            const data = state.userCache.get(uid);
            if (data) {
                data.unreadCount = count;
            }
        }
    } catch (e) {
        console.error('Failed to load unread counts:', e);
    }
}

export function clearUnreadCount(uid) {
    const data = state.userCache.get(uid);
    if (data) {
        data.unreadCount = 0;
        saveUnreadCounts();
    }
}

// 🆕 СОХРАНЕНИЕ НЕПРОЧИТАННЫХ ГРУППОВЫХ СООБЩЕНИЙ
export function saveGroupUnreadCounts() {
    try {
        const counts = {};
        if (state.groups) {
            state.groups.forEach(group => {
                if (group.unreadCount && group.unreadCount > 0) {
                    counts[group.id] = group.unreadCount;
                }
            });
        }
        localStorage.setItem('amini_group_unread', JSON.stringify(counts));
    } catch (e) {
        console.error("Failed to save group unread counts:", e);
    }
}

export function loadGroupUnreadCounts() {
    try {
        const saved = localStorage.getItem('amini_group_unread');
        if (!saved || !state.groups) return;
        const counts = JSON.parse(saved);
        state.groups.forEach(group => {
            if (counts[group.id]) {
                group.unreadCount = counts[group.id];
            }
        });
    } catch (e) {
        console.error("Failed to load group unread counts:", e);
    }
}