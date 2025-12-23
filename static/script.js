const conversationList = document.getElementById('conversation-list');
const newChatBtn = document.getElementById('new-chat-btn');
const chatMessages = document.getElementById('chat-messages');
const chatForm = document.getElementById('chat-form');
const userInput = document.getElementById('user-input');
const sendBtn = document.getElementById('send-btn');
const stopBtn = document.getElementById('stop-btn');
const currentChatIdTitle = document.getElementById('current-chat-id');
const providerSelect = document.getElementById('provider-select');
const modelSelect = document.getElementById('model-select');

let currentConversationId = null;
let isGenerating = false;

const modelsByProvider = {
    googleai: [
        { id: 'googleai/gemini-2.5-flash', name: 'Gemini 2.5 Flash' },
        { id: 'googleai/gemini-2.5-pro', name: 'Gemini 2.5 Pro' },
        { id: 'googleai/gemini-2.0-flash-exp', name: 'Gemini 2.0 Flash Exp' }
    ],
    openai: [
        { id: 'openai/gpt-4o', name: 'GPT-4o' },
        { id: 'openai/gpt-4o-mini', name: 'GPT-4o mini' },
        { id: 'openai/gpt-3.5-turbo', name: 'GPT-3.5 Turbo' }
    ],
    anthropic: [
        { id: 'anthropic/claude-3-5-sonnet', name: 'Claude 3.5 Sonnet' },
        { id: 'anthropic/claude-3-opus', name: 'Claude 3 Opus' },
        { id: 'anthropic/claude-3-haiku', name: 'Claude 3 Haiku' }
    ],
    ollama: [
        { id: 'ollama/gemma2', name: 'Gemma 2' },
        { id: 'ollama/llama3.1', name: 'Llama 3.1' },
        { id: 'ollama/mistral', name: 'Mistral' }
    ]
};

function updateModelOptions() {
    const provider = providerSelect.value;
    const models = modelsByProvider[provider] || [];
    modelSelect.innerHTML = '';
    models.forEach(m => {
        const opt = document.createElement('option');
        opt.value = m.id;
        opt.textContent = m.name;
        modelSelect.appendChild(opt);
    });
}

providerSelect.onchange = updateModelOptions;
updateModelOptions();

async function fetchConversations() {
    const res = await fetch('/api/conversations');
    const list = await res.json();
    renderConversationList(list);
}

function renderConversationList(list) {
    conversationList.innerHTML = '';
    list.forEach(item => {
        const li = document.createElement('li');
        li.className = 'conversation-item';
        if (item.id === currentConversationId) li.classList.add('active');

        let displayTitle = item.title || `Chat ${item.id.substring(0, 8)}...`;
        if (displayTitle.length > 25) displayTitle = displayTitle.substring(0, 22) + '...';
        li.textContent = displayTitle;

        li.onclick = () => selectConversation(item.id);
        conversationList.appendChild(li);
    });
}

async function createConversation() {
    const res = await fetch('/api/conversations', { method: 'POST' });
    const sess = await res.json();
    currentConversationId = sess.id;
    await fetchConversations();
    selectConversation(sess.id);
}

async function selectConversation(id) {
    currentConversationId = id;
    currentChatIdTitle.textContent = `Chat: ${id.substring(0, 8)}...`;

    document.querySelectorAll('.conversation-item').forEach(el => {
        // Find by content is risky, let's just re-fetch list or hope it's fast
    });
    // Just refresh the list to show titles properly
    await fetchConversations();

    userInput.disabled = false;
    sendBtn.disabled = false;

    const res = await fetch(`/api/conversations/${id}`);
    const sess = await res.json();
    if (sess.title) {
        currentChatIdTitle.textContent = sess.title;
    } else {
        currentChatIdTitle.textContent = `Chat: ${id.substring(0, 8)}...`;
    }
    renderMessages(sess.messages || []);
}

function renderMessages(messages) {
    chatMessages.innerHTML = '';
    if (messages.length === 0) {
        chatMessages.innerHTML = `
            <div class="welcome-message">
                <h3>Conversation Started</h3>
                <p>Send a message to begin.</p>
            </div>
        `;
        return;
    }

    messages.forEach((msg, index) => {
        appendMessage(msg.role, msg.content.map(p => p.text).join('\n'), index);
    });
    chatMessages.scrollTop = chatMessages.scrollHeight;
}

function appendMessage(role, text, index = null) {
    const wrapper = document.createElement('div');
    wrapper.className = 'message-wrapper';

    const div = document.createElement('div');
    div.className = `message ${role === 'user' ? 'user' : 'bot'}`;
    div.textContent = text;

    wrapper.appendChild(div);

    if (role === 'user' && index !== null) {
        const editBtn = document.createElement('button');
        editBtn.className = 'edit-btn';
        editBtn.textContent = 'Edit';
        editBtn.onclick = () => editMessage(index, text);
        wrapper.appendChild(editBtn);
    }

    chatMessages.appendChild(wrapper);
    chatMessages.scrollTop = chatMessages.scrollHeight;
    return div;
}

async function editMessage(index, oldText) {
    const newText = prompt("Edit your message:", oldText);
    if (newText === null || newText.trim() === "" || newText === oldText) return;

    // Trigger generation with index
    await sendMessage(newText.trim(), index);
}

chatForm.onsubmit = async (e) => {
    e.preventDefault();
    const text = userInput.value.trim();
    if (!text || !currentConversationId || isGenerating) return;
    userInput.value = '';
    await sendMessage(text);
};

async function sendMessage(text, editIndex = null) {
    if (isGenerating) return;
    isGenerating = true;

    // Toggle buttons
    sendBtn.style.display = 'none';
    stopBtn.style.display = 'inline-block';

    if (editIndex !== null) {
        // Truncate UI messages from editIndex
        const allWrappers = chatMessages.querySelectorAll('.message-wrapper');
        for (let i = allWrappers.length - 1; i >= editIndex; i--) {
            allWrappers[i].remove();
        }
    }

    appendMessage('user', text, editIndex !== null ? editIndex : chatMessages.querySelectorAll('.message-wrapper').length);
    const botMsgDiv = appendMessage('bot', '...');
    botMsgDiv.classList.add('typing');

    try {
        const response = await fetch(`/api/conversations/${currentConversationId}`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({
                text: text,
                provider: providerSelect.value,
                model: modelSelect.value,
                index: editIndex
            })
        });

        const reader = response.body.getReader();
        const decoder = new TextDecoder();
        let fullText = '';
        botMsgDiv.textContent = '';

        while (true) {
            const { done, value } = await reader.read();
            if (done) break;

            const chunk = decoder.decode(value);
            const lines = chunk.split('\n');
            for (const line of lines) {
                if (line.startsWith('data: ')) {
                    try {
                        const data = JSON.parse(line.substring(6));
                        if (data.content) {
                            for (const part of data.content) {
                                if (part.text) {
                                    fullText += part.text;
                                    botMsgDiv.textContent = fullText;
                                    chatMessages.scrollTop = chatMessages.scrollHeight;
                                }
                            }
                        }
                    } catch (e) {
                        // Not a partial message or end of stream
                    }
                } else if (line.startsWith('event: done')) {
                    // Handled by loop break
                } else if (line.startsWith('event: error')) {
                    // Handle error message in next line
                }
            }
        }
        botMsgDiv.classList.remove('typing');

        // If this was the first message, wait a bit and refresh list to get the title
        const wrapperCount = chatMessages.querySelectorAll('.message-wrapper').length;
        if (wrapperCount <= 2) { // User msg + Bot msg
            setTimeout(async () => {
                await fetchConversations();
                // Also update header title
                const res = await fetch(`/api/conversations/${currentConversationId}`);
                const sess = await res.json();
                if (sess.title) {
                    currentChatIdTitle.textContent = sess.title;
                }
            }, 2000);
        }
    } catch (err) {
        botMsgDiv.textContent = 'Error: Failed to get response.';
        botMsgDiv.classList.remove('typing');
    } finally {
        isGenerating = false;
        sendBtn.style.display = 'inline-block';
        stopBtn.style.display = 'none';
    }
}

stopBtn.onclick = async () => {
    if (!currentConversationId) return;
    await fetch(`/api/stop/${currentConversationId}`, { method: 'POST' });
};

newChatBtn.onclick = createConversation;
fetchConversations();
