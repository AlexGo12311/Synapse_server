import { state } from './state.js';
import { icon } from './icons.js';

let activeChatRequest = 0;
let wallpaperRenderRequest = 0;
let activeWallpaperObjectURL = '';

function currentChatID() {
    if (state.activeGroupId) return 'group:' + state.activeGroupId;
    if (!state.activeTargetId || !state.userId) return '';
    return [String(state.userId), String(state.activeTargetId)].sort().join(':');
}

function clearWallpaper(log, chatArea) {
    log?.classList.remove('has-wallpaper');
    log?.style.removeProperty('--chat-wallpaper-image');
    chatArea?.classList.remove('has-chat-wallpaper');
    chatArea?.style.removeProperty('--chat-wallpaper-image');
    if (activeWallpaperObjectURL) {
        URL.revokeObjectURL(activeWallpaperObjectURL);
        activeWallpaperObjectURL = '';
    }
}

async function applyWallpaper(path) {
    const log = document.getElementById('log');
    const chatArea = document.querySelector('.chat-area');
    if (!log) return;

    const requestID = ++wallpaperRenderRequest;
    const validPath = typeof path === 'string' && path.startsWith('/uploads/chat-wallpapers/');
    const chatID = currentChatID();
    if (!validPath || !chatID || !state.token) {
        clearWallpaper(log, chatArea);
        return;
    }

    try {
        // The image endpoint requires the user's JWT and checks that this exact
        // chat wallpaper belongs to the requesting user.
        const response = await fetch('/chat/wallpaper/image?chat_id=' + encodeURIComponent(chatID), {
            headers: { Authorization: 'Bearer ' + state.token }
        });
        if (!response.ok) throw new Error('Unable to load chat wallpaper');
        const blob = await response.blob();
        if (!blob.type.startsWith('image/')) throw new Error('Invalid wallpaper response');
        const objectURL = URL.createObjectURL(blob);

        if (requestID !== wallpaperRenderRequest || chatID !== currentChatID()) {
            URL.revokeObjectURL(objectURL);
            return;
        }
        if (activeWallpaperObjectURL) URL.revokeObjectURL(activeWallpaperObjectURL);
        activeWallpaperObjectURL = objectURL;

        const wallpaperImage = 'url("' + objectURL + '")';
        log.classList.add('has-wallpaper');
        log.style.setProperty('--chat-wallpaper-image', wallpaperImage);
        chatArea?.classList.add('has-chat-wallpaper');
        chatArea?.style.setProperty('--chat-wallpaper-image', wallpaperImage);
    } catch (error) {
        console.warn('Wallpaper image load failed:', error);
        if (requestID === wallpaperRenderRequest) clearWallpaper(log, chatArea);
    }
}

function setStatus(message, isError = false) {
    const status = document.getElementById('wallpaperStatus');
    if (!status) return;
    status.textContent = message;
    status.classList.toggle('error', isError);
}

export async function load() {
    const chatID = currentChatID();
    const requestID = ++activeChatRequest;
    if (!chatID || !state.token) {
        await applyWallpaper('');
        return;
    }
    try {
        const response = await fetch('/chat/wallpaper?chat_id=' + encodeURIComponent(chatID), {
            headers: { Authorization: 'Bearer ' + state.token }
        });
        if (!response.ok) throw new Error('Unable to load chat appearance');
        const result = await response.json();
        if (requestID === activeChatRequest && currentChatID() === chatID) {
            await applyWallpaper(result.wallpaper || '');
        }
    } catch (error) {
        console.warn('Wallpaper load failed:', error);
        if (requestID === activeChatRequest) await applyWallpaper('');
    }
}

export async function upload(file) {
    const chatID = currentChatID();
    if (!chatID) throw new Error('Open a conversation first');
    if (!file || !['image/jpeg', 'image/png'].includes(file.type)) {
        throw new Error('Choose a JPEG or PNG image');
    }
    if (file.size > 5 * 1024 * 1024) throw new Error('Image size must not exceed 5 MB');

    const form = new FormData();
    form.append('chat_id', chatID);
    form.append('wallpaper', file);
    const response = await fetch('/chat/wallpaper', {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + state.token },
        body: form
    });
    if (!response.ok) throw new Error(await response.text());
    const result = await response.json();
    await applyWallpaper(result.wallpaper);
    return result.wallpaper;
}

export async function remove() {
    const chatID = currentChatID();
    if (!chatID) throw new Error('Open a conversation first');
    const response = await fetch('/chat/wallpaper?chat_id=' + encodeURIComponent(chatID), {
        method: 'DELETE',
        headers: { Authorization: 'Bearer ' + state.token }
    });
    if (!response.ok) throw new Error(await response.text());
    await applyWallpaper('');
}

export function initWallpapers() {
    const openButton = document.getElementById('wallpaperBtn');
    const overlay = document.getElementById('wallpaperOverlay');
    const chooseButton = document.getElementById('chooseWallpaperBtn');
    const removeButton = document.getElementById('removeWallpaperBtn');
    const closeButton = document.getElementById('closeWallpaperBtn');
    const input = document.getElementById('wallpaperInput');

    if (openButton) openButton.innerHTML = icon('image');
    openButton?.addEventListener('click', () => {
        setStatus('');
        overlay?.classList.add('open');
    });
    chooseButton?.addEventListener('click', () => input?.click());
    closeButton?.addEventListener('click', () => overlay?.classList.remove('open'));
    overlay?.addEventListener('click', event => {
        if (event.target === overlay) overlay.classList.remove('open');
    });
    input?.addEventListener('change', async () => {
        const file = input.files?.[0];
        if (!file) return;
        try {
            setStatus('Uploading image…');
            await upload(file);
            setStatus('Chat wallpaper updated');
            overlay?.classList.remove('open');
        } catch (error) {
            setStatus(error.message || 'Unable to upload wallpaper', true);
        } finally {
            input.value = '';
        }
    });
    removeButton?.addEventListener('click', async () => {
        try {
            await remove();
            setStatus('Default chat background restored');
            overlay?.classList.remove('open');
        } catch (error) {
            setStatus(error.message || 'Unable to remove wallpaper', true);
        }
    });
}
