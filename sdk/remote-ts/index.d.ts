export declare function signWebhook(secret: string, timestamp: number | string, rawBody: string | Uint8Array): string;
export declare function verifyWebhookSignature(options: { secret: string | string[]; timestamp: string | number; signature: string; rawBody: string | Uint8Array; now?: number; replayWindowSeconds?: number }): boolean;
export declare class MemoryEventDeduplicator {
  constructor(ttlMs?: number);
  checkAndMark(eventId: string, now?: number): boolean;
}
export declare function verifyWebhookEvent(options: { headers: Record<string, string>; rawBody: string | Uint8Array; secret: string | string[]; now: number; deduplicator?: MemoryEventDeduplicator }): { accepted: boolean; duplicate?: boolean; reason?: string };
export declare function requestSlotSessionToken(options: { windowLike: Window; hostOrigin: string; resourceId?: string; slot: string; timeoutMs?: number }): Promise<string>;
