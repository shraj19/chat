export type ChannelType = "dm" | "group";

export type WSConnectionState = "disconnected" | "connecting" | "connected";

// Frames sent FROM browser TO Go server
export type OutgoingWSFrame =
  | { type: "subscribe"; channel_type: ChannelType; channel_id: string }
  | { type: "unsubscribe"; channel_type: ChannelType; channel_id: string }
  | {
      type: "message";
      channel_type: ChannelType;
      channel_id: string;
      content: string;
      client_id: string;
    };

// Frames pushed FROM Go server TO browser
export interface IncomingWSMessage {
  type: "message";
  id: string;
  channel_type: ChannelType;
  channel_id: string;
  sender_id: string;
  sender_username?: string;
  content: string;
  client_id?: string;
  created_at: string;
}

export type IncomingWSFrame =
  | IncomingWSMessage
  | { type: "subscribe_ack"; channel_type: ChannelType; channel_id: string }
  | { type: "unsubscribe_ack"; channel_type: ChannelType; channel_id: string }
  | { type: "error"; error: string };

type MessageListener = (msg: IncomingWSMessage) => void;
type StateListener = (state: WSConnectionState) => void;

class RelayWebSocket {
  private socket: WebSocket | null = null;
  private username: string | null = null;
  private shouldReconnect = false;
  private reconnectAttempts = 0;
  private reconnectTimer: number | null = null;

  // Tracks active channels as "dm:<uuid>" or "group:<uuid>"
  private subscriptions = new Set<string>();
  private pendingQueue: OutgoingWSFrame[] = [];

  private messageListeners = new Set<MessageListener>();
  private stateListeners = new Set<StateListener>();
  private state: WSConnectionState = "disconnected";

  private getBaseUrl(): string {
    if (import.meta.env.VITE_WS_URL) {
      return import.meta.env.VITE_WS_URL;
    }
    const protocol = window.location.protocol === "https:" ? "wss:" : "ws:";
    return `${protocol}//${window.location.host}/api/ws`;
  }

  private setState(next: WSConnectionState) {
    this.state = next;
    this.stateListeners.forEach((fn) => fn(next));
  }

  connect(username: string) {
    if (
      this.socket &&
      (this.socket.readyState === WebSocket.OPEN ||
        this.socket.readyState === WebSocket.CONNECTING)
    ) {
      return;
    }

    this.username = username;
    this.shouldReconnect = true;
    this.setState("connecting");

    const url = `${this.getBaseUrl()}?username=${encodeURIComponent(username)}`;
    const ws = new WebSocket(url);
    this.socket = ws;

    ws.onopen = () => {
      this.reconnectAttempts = 0;
      this.setState("connected");

      // 1. Re-subscribe to all active channels after connect/reconnect
      this.subscriptions.forEach((key) => {
        const [channel_type, channel_id] = key.split(":") as [ChannelType, string];
        this.sendRaw({ type: "subscribe", channel_type, channel_id });
      });

      // 2. Flush any frames queued while connecting
      while (this.pendingQueue.length > 0) {
        const frame = this.pendingQueue.shift()!;
        this.sendRaw(frame);
      }
    };

    ws.onmessage = (event) => {
      try {
        const frame: IncomingWSFrame = JSON.parse(event.data);
        if (frame.type === "message") {
          this.messageListeners.forEach((fn) => fn(frame));
        } else if (frame.type === "error") {
          console.error("[WS Server Error]:", frame.error);
        }
      } catch (err) {
        console.error("[WS Parse Error]:", err);
      }
    };

    ws.onclose = () => {
      this.socket = null;
      this.setState("disconnected");
      if (this.shouldReconnect && this.username) {
        this.scheduleReconnect();
      }
    };

    ws.onerror = () => {
      // Browser always fires onclose right after onerror, which triggers reconnect
      ws.close();
    };
  }

  disconnect() {
    this.shouldReconnect = false;
    if (this.reconnectTimer !== null) {
      window.clearTimeout(this.reconnectTimer);
      this.reconnectTimer = null;
    }
    this.subscriptions.clear();
    this.pendingQueue = [];
    this.socket?.close();
    this.socket = null;
    this.setState("disconnected");
  }

  private scheduleReconnect() {
    // Exponential backoff: 1s, 2s, 4s, 8s... capped at 15s
    const delay = Math.min(1000 * 2 ** this.reconnectAttempts, 15000);
    this.reconnectAttempts += 1;

    this.reconnectTimer = window.setTimeout(() => {
      if (this.shouldReconnect && this.username) {
        this.connect(this.username);
      }
    }, delay);
  }

  private sendRaw(frame: OutgoingWSFrame) {
    if (this.socket?.readyState === WebSocket.OPEN) {
      this.socket.send(JSON.stringify(frame));
    } else {
      this.pendingQueue.push(frame);
    }
  }

  subscribe(channelType: ChannelType, channelId: string) {
    const key = `${channelType}:${channelId}`;
    if (this.subscriptions.has(key)) return;

    this.subscriptions.add(key);
    this.sendRaw({
      type: "subscribe",
      channel_type: channelType,
      channel_id: channelId,
    });
  }

  unsubscribe(channelType: ChannelType, channelId: string) {
    const key = `${channelType}:${channelId}`;
    if (!this.subscriptions.delete(key)) return;

    this.sendRaw({
      type: "unsubscribe",
      channel_type: channelType,
      channel_id: channelId,
    });
  }

  sendMessage(channelType: ChannelType, channelId: string, content: string): string {
    const clientId = crypto.randomUUID();
    this.sendRaw({
      type: "message",
      channel_type: channelType,
      channel_id: channelId,
      content,
      client_id: clientId,
    });
    return clientId;
  }

  onMessage(listener: MessageListener): () => void {
    this.messageListeners.add(listener);
    return () => this.messageListeners.delete(listener);
  }

  onStateChange(listener: StateListener): () => void {
    this.stateListeners.add(listener);
    listener(this.state);
    return () => this.stateListeners.delete(listener);
  }
}

export const wsClient = new RelayWebSocket();