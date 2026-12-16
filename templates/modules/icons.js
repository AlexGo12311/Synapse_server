const paths = {
  users: '<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  search: '<circle cx="11" cy="11" r="7"/><path d="m20 20-4-4"/>',
  message: '<path d="M21 11.5a8.4 8.4 0 0 1-.9 3.8 8.5 8.5 0 0 1-7.6 4.7 8.4 8.4 0 0 1-3.8-.9L3 21l1.9-5.7a8.4 8.4 0 0 1-.9-3.8 8.5 8.5 0 0 1 4.7-7.6 8.4 8.4 0 0 1 3.8-.9h.5a8.5 8.5 0 0 1 8 8z"/>',
  key: '<circle cx="8" cy="15" r="5"/><path d="m21 2-9.6 9.6M15.5 7.5l3 3L22 7l-3-3"/>',
  keyLock: '<rect x="3" y="11" width="11" height="10" rx="2"/><path d="M6 11V8a2.5 2.5 0 0 1 5 0v3"/><circle cx="17.5" cy="14" r="2"/><path d="m19 15.5 3 3V21h-2v-2h-2"/>',
  settings: '<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.8 1.8 0 0 0 .4 2l-1.6 2.8a1.8 1.8 0 0 0-2.2.1l-.5 1.1h-3.2l-.3-1.2a1.8 1.8 0 0 0-1.9-.9l-1.1.4-1.6-2.8.8-.9a1.8 1.8 0 0 0 0-2.1l-.8-.9 1.6-2.8 1.1.4a1.8 1.8 0 0 0 1.9-.9l.3-1.2h3.2l.3 1.2a1.8 1.8 0 0 0 1.9.9l1.1-.4 1.6 2.8-.8.9a1.8 1.8 0 0 0 0 2.1z"/>',
  image: '<rect x="3" y="3" width="18" height="18" rx="3"/><circle cx="8.5" cy="8.5" r="1.5"/><path d="m21 15-5-5L5 21"/>',
  shield: '<path d="M12 22s8-4 8-11V5l-8-3-8 3v6c0 7 8 11 8 11z"/><path d="m9 12 2 2 4-4"/>',
  palette: '<path d="M12 22a10 10 0 1 1 10-10c0 1.7-1.3 3-3 3h-1.7a1.3 1.3 0 0 0-1 2.1A2.8 2.8 0 0 1 14 22z"/><circle cx="7.5" cy="10" r="1"/><circle cx="11" cy="6.5" r="1"/><circle cx="16" cy="8" r="1"/>',
  sun: '<circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M2 12h2m16 0h2M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42"/>',
  moon: '<path d="M20.9 13A9 9 0 0 1 11 3.1 9 9 0 1 0 20.9 13z"/>',
  globe: '<circle cx="12" cy="12" r="10"/><path d="M2 12h20M12 2a15 15 0 0 1 0 20M12 2a15 15 0 0 0 0 20"/>',
  send: '<path d="m22 2-7 20-4-9-9-4 20-7zM22 2 11 13"/>',
  forward: '<path d="M15 17l5-5-5-5"/><path d="M20 12H9a5 5 0 0 0-5 5v2"/>',
  reply: '<path d="m9 17-5-5 5-5"/><path d="M4 12h11a5 5 0 0 1 5 5v2"/>',
  close: '<path d="m18 6-12 12M6 6l12 12"/>',
  copy: '<rect x="8" y="8" width="13" height="13" rx="2"/><path d="M16 8V5a2 2 0 0 0-2-2H5a2 2 0 0 0-2 2v9a2 2 0 0 0 2 2h3"/>',
  lock: '<rect x="4" y="10" width="16" height="11" rx="2"/><path d="M8 10V7a4 4 0 1 1 8 0v3"/>',
  pencil: '<path d="m16 4 4 4L8 20H4v-4z"/><path d="m14 6 4 4"/>',
  trash: '<path d="M3 6h18M8 6V4h8v2m3 0-1 14H6L5 6m4 4v6m6-6v6"/>',
  arrowLeft: '<path d="m15 18-6-6 6-6M9 12h12"/>',
  mapPin: '<path d="M20 10c0 5-8 12-8 12S4 15 4 10a8 8 0 1 1 16 0Z"/><circle cx="12" cy="10" r="2.5"/>',
  check: '<path d="m5 12 4 4L19 6"/>',
  logOut: '<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5M21 12H9"/>'
};

export function icon(name, className = 'ui-icon') {
    return '<svg class="' + className + '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true" focusable="false">' + (paths[name] || paths.message) + '</svg>';
}

function replaceIcon(element, name) {
    if (element) element.innerHTML = icon(name);
}

function prefixIcon(element, name) {
    if (!element) return;
    let holder = element.querySelector(':scope > .ui-icon-prefix');
    if (!holder) {
        holder = document.createElement('span');
        holder.className = 'ui-icon-prefix';
        holder.setAttribute('aria-hidden', 'true');
        element.prepend(holder);
    }
    holder.innerHTML = icon(name);
}

function prefixHeading(selector, name) {
    document.querySelectorAll(selector).forEach(element => {
        for (const node of Array.from(element.childNodes)) {
            if (node.nodeType === Node.TEXT_NODE && /\p{Extended_Pictographic}/u.test(node.textContent)) {
                node.textContent = node.textContent.replace(/\p{Extended_Pictographic}/gu, '').trimStart();
            }
        }
        prefixIcon(element, name);
    });
}

export function hydrateInterfaceIcons() {
    const replacements = [
        ['#newGroupBtn span', 'users'],
        ['#newChatBtn span', 'plus'],
        ['.search-icon', 'search'],
        ['.chat-search-btn', 'search'],
        ['.encryption-btn', 'shield'],
        ['.tab-btn[data-tab="chats"] .tab-icon', 'message'],
        ['.tab-btn[data-tab="keys"] .tab-icon', 'keyLock'],
        ['.tab-btn[data-tab="settings"] .tab-icon', 'settings'],
        ['.welcome-action-btn:nth-child(1) .welcome-action-icon', 'palette'],
        ['.welcome-action-btn:nth-child(2) .welcome-action-icon', 'globe'],
        ['.welcome-action-btn:nth-child(3) .welcome-action-icon', 'shield'],
        ['.keys-icon', 'key'],
        ['.warning-icon', 'shield'],
        ['.encryption-shared-icon', 'lock'],
        ['#noChatsState .empty-icon', 'message'],
        ['#searchEmptyState .empty-icon', 'search'],
        ['#newChatEmpty .empty-icon', 'users'],
        ['.theme-mode-toggle [data-mode="light"] span:first-child', 'sun'],
        ['.theme-mode-toggle [data-mode="dark"] span:first-child', 'moon'],
        ['.logout-icon', 'logOut'],
        ['.profile-back-btn span', 'arrowLeft'],
        ['.group-info-back', 'arrowLeft']
    ];
    replacements.forEach(([selector, name]) => {
        document.querySelectorAll(selector).forEach(element => replaceIcon(element, name));
    });

    [
        ['[data-i18n="language"]', 'globe'],
        ['[data-i18n="appearance"]', 'sun'],
        ['[data-i18n="color_theme"]', 'palette'],
        ['[data-i18n="profile_color"]', 'palette'],
        ['[data-i18n="copy_key"]', 'copy'],
        ['[data-i18n="copy_code"]', 'copy'],
        ['[data-i18n="edit_profile"]', 'pencil'],
        ['[data-i18n="edit"]', 'pencil'],
        ['[data-i18n="edit_bio"]', 'pencil'],
        ['[data-i18n="add_bio"]', 'plus'],
        ['[data-i18n="save"]', 'check'],
        ['[data-i18n="cancel"]', 'close'],
        ['[data-i18n="map_hint"]', 'mapPin']
    ].forEach(([selector, name]) => {
        document.querySelectorAll(selector).forEach(element => prefixIcon(element, name));
    });

    prefixHeading('#newChatOverlay .new-chat-header h3', 'pencil');
    prefixHeading('#encryptionOverlay .encryption-header h3', 'shield');
    prefixHeading('#createGroupOverlay .new-chat-header h3', 'users');
    prefixHeading('#addMembersOverlay .new-chat-header h3', 'users');
    prefixHeading('#renameGroupOverlay .new-chat-header h3', 'pencil');
}
