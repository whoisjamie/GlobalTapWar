'use client';

import { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { useRouter, useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { fetchAPI } from '@/lib/api';

interface WarMeta {
    war_id: number;
    starts_at: string;
    ends_at: string;
    status: string;
}

interface JoinResponse {
    session_id: string;
    entry_type: string;
    credits?: number;
    has_pass?: boolean;
    group_id?: number | null;
}

type Phase = 'loading' | 'waiting' | 'active' | 'submitting' | 'error';

function WarContent() {
    const searchParams = useSearchParams();
    const warId = searchParams.get('war_id');
    const groupChatID = searchParams.get('group_chat_id');
    const groupToken = searchParams.get('group_token');
    const router = useRouter();

    const [war, setWar] = useState<WarMeta | null>(null);
    const [phase, setPhase] = useState<Phase>('loading');
    const [countdownMs, setCountdownMs] = useState(0);
    const [taps, setTaps] = useState(0);
    const [serverTaps, setServerTaps] = useState(0);
    const [sessionId, setSessionId] = useState('');
    const [entryType, setEntryType] = useState('');
    const [errorMessage, setErrorMessage] = useState('');
    const [limitReached, setLimitReached] = useState(false);
    const [purchasing, setPurchasing] = useState(false);

    const phaseRef = useRef<Phase>('loading');
    const tapsRef = useRef(0);
    const pendingDeltaRef = useRef(0);
    const seqRef = useRef(0);
    const submittedRef = useRef(false);
    const loopRef = useRef<NodeJS.Timeout>();
    const flushRef = useRef<NodeJS.Timeout>();
    const offsetRef = useRef(0);
    const warRef = useRef<WarMeta | null>(null);
    const sessionRef = useRef('');

    useEffect(() => {
        if (!warId) {
            router.push('/');
            return;
        }
        init(Number(warId));
        return () => {
            if (loopRef.current) clearInterval(loopRef.current);
            if (flushRef.current) clearInterval(flushRef.current);
        };
    }, [warId]);

    useEffect(() => { phaseRef.current = phase; }, [phase]);
    useEffect(() => { warRef.current = war; }, [war]);
    useEffect(() => { sessionRef.current = sessionId; }, [sessionId]);

    const handleKeyDown = useCallback((e: KeyboardEvent) => {
        if (e.code === 'Space' && phaseRef.current === 'active') {
            e.preventDefault();
            handleTapRaw();
        }
    }, []);

    useEffect(() => {
        window.addEventListener('keydown', handleKeyDown);
        return () => window.removeEventListener('keydown', handleKeyDown);
    }, [handleKeyDown]);

    const init = async (targetId: number) => {
        try {
            setPhase('loading');
            const data = await fetchAPI<{ server_time?: string; current_war: WarMeta }>('/war/current');
            if (data.server_time) {
                offsetRef.current = new Date(data.server_time).getTime() - Date.now();
            }

            const current = data.current_war;
            if (!current || current.war_id !== targetId) {
                setErrorMessage('This war is no longer joinable.');
                setPhase('error');
                return;
            }
            setWar(current);
            const joined = await joinWar(targetId);
            setSessionId(joined.session_id);
            setEntryType(joined.entry_type);
            setPhase('waiting');
            runGameLoop(current);
            loopRef.current = setInterval(() => runGameLoop(current), 50);
            flushRef.current = setInterval(() => flushTapBatch(), 250);
        } catch (err: any) {
            setErrorMessage(err.message || 'Failed to initialize.');
            setPhase('error');
        }
    };

    const joinWar = async (id: number): Promise<JoinResponse> => {
        try {
            return await fetchAPI<JoinResponse>('/war/join', {
                method: 'POST',
                body: JSON.stringify({
                    war_id: id,
                    group_chat_id: groupChatID ? Number(groupChatID) : undefined,
                    group_token: groupToken || undefined,
                }),
            });
        } catch (err: any) {
            if (err.error === 'daily_limit_reached') {
                setLimitReached(true);
                throw new Error('Daily free attempt used. Buy a ticket or pass to keep playing.');
            }
            throw new Error(err.message || 'Join failed.');
        }
    };

    const buyAttempt = async () => {
        setPurchasing(true);
        setErrorMessage('');
        try {
            const res = await fetchAPI<{ url: string }>('/payment/invoice', {
                method: 'POST',
                body: JSON.stringify({ sku: 'ticket_1' }),
            });
            const tg = window.Telegram?.WebApp;
            if (res.url && tg?.openInvoice) {
                tg.openInvoice(res.url, (status: string) => {
                    if (status === 'paid') {
                        tg.showAlert?.('Payment successful. Rejoining arena...');
                        setLimitReached(false);
                        if (warId) init(Number(warId));
                    } else {
                        setErrorMessage(`Payment ${status}.`);
                    }
                });
            } else {
                setErrorMessage('Open this inside Telegram to complete payment.');
            }
        } catch (e: any) {
            setErrorMessage(e.message || 'Payment error');
        } finally {
            setPurchasing(false);
        }
    };

    const runGameLoop = (w: WarMeta) => {
        if (submittedRef.current || phaseRef.current === 'error') return;
        const now = Date.now() + offsetRef.current;
        const start = new Date(w.starts_at).getTime();
        const end = new Date(w.ends_at).getTime();
        if (now < start) {
            setPhase('waiting');
            setCountdownMs(start - now);
        } else if (now >= start && now < end) {
            setPhase('active');
            setCountdownMs(end - now);
        } else {
            setPhase('submitting');
            setCountdownMs(0);
            if (loopRef.current) clearInterval(loopRef.current);
            if (!submittedRef.current) {
                submittedRef.current = true;
                doSubmit(w.war_id);
            }
        }
    };

    const flushTapBatch = async () => {
        const currentWar = warRef.current;
        const currentSession = sessionRef.current;
        const delta = pendingDeltaRef.current;
        if (!currentWar || !currentSession || delta <= 0 || phaseRef.current !== 'active') return;
        pendingDeltaRef.current = 0;
        seqRef.current += 1;
        const elapsed = Math.max(0, Math.min(5500, Math.round(Date.now() + offsetRef.current - new Date(currentWar.starts_at).getTime())));
        try {
            const res = await fetchAPI<{ tap_total: number }>('/war/taps/batch', {
                method: 'POST',
                body: JSON.stringify({
                    war_id: currentWar.war_id,
                    session_id: currentSession,
                    seq: seqRef.current,
                    tap_delta: delta,
                    client_elapsed_ms: elapsed,
                }),
            });
            setServerTaps(res.tap_total);
        } catch {
            pendingDeltaRef.current += delta;
            seqRef.current -= 1;
        }
    };

    const handleTapRaw = () => {
        tapsRef.current += 1;
        pendingDeltaRef.current += 1;
        setTaps(tapsRef.current);
        window.Telegram?.WebApp?.HapticFeedback?.impactOccurred('medium');
    };

    const doSubmit = async (wid: number) => {
        await flushTapBatch();
        try {
            const res = await fetchAPI<{ rank: number; taps: number }>('/war/submit', {
                method: 'POST',
                body: JSON.stringify({ war_id: wid, session_id: sessionRef.current }),
            });
            router.push(`/results?war_id=${wid}&taps=${res.taps}&rank=${res.rank}${groupChatID ? `&group_chat_id=${groupChatID}` : ''}`);
        } catch (err: any) {
            if (err.error === 'already_submitted') {
                router.push(`/results?war_id=${wid}&taps=${serverTaps || tapsRef.current}&msg=already_submitted`);
                return;
            }
            setErrorMessage(err.message || 'Submission failed.');
            setPhase('error');
        }
    };

    const formatWaiting = (ms: number) => {
        const sec = Math.ceil(ms / 1000);
        return `${Math.floor(sec / 60)}:${(sec % 60).toString().padStart(2, '0')}`;
    };

    if (phase === 'loading') {
        return <div className="container justify-center items-center font-mono tracking-widest text-primary animate-pulse">CONNECTING...</div>;
    }

    if (phase === 'error') {
        return (
            <div className="container justify-center items-center text-center gap-4">
                <div className="error-banner">{errorMessage}</div>
                {limitReached && (
                    <button onClick={buyAttempt} disabled={purchasing} className="btn max-w-xs">
                        {purchasing ? 'OPENING PAYMENT...' : 'BUY 1 TICKET'}
                    </button>
                )}
                <Link href="/shop" className="btn btn-secondary max-w-xs">View Passes</Link>
                <Link href="/" className="text-sm text-muted hover:text-primary">Return to lobby</Link>
            </div>
        );
    }

    return (
        <div className="container justify-center items-center select-none relative overflow-hidden bg-black">
            <div className={`absolute inset-0 transition-opacity duration-500 ${phase === 'active' ? 'opacity-20' : 'opacity-0'} bg-primary blur-[120px]`} />

            {phase === 'waiting' && (
                <div className="text-center relative z-10">
                    <div className="text-sm font-bold text-primary uppercase tracking-[0.3em] mb-8 animate-pulse">
                        {entryType ? `${entryType} entry locked` : 'Syncing'}
                    </div>
                    <div className="text-[96px] sm:text-[120px] font-black tabular-nums leading-none text-white">
                        {Math.ceil(countdownMs / 1000) <= 3 ? Math.ceil(countdownMs / 1000) : formatWaiting(countdownMs)}
                    </div>
                </div>
            )}

            {phase === 'active' && (
                <div className="w-full flex flex-col items-center relative z-10 h-full justify-between py-12">
                    <div className="text-center">
                        <div className="text-6xl font-black font-mono text-white tabular-nums">{(countdownMs / 1000).toFixed(1)}</div>
                        <div className="text-xs text-muted uppercase tracking-widest mt-2">Time Remaining</div>
                    </div>

                    <button className="tap-area active:scale-95 transition-transform" onPointerDown={handleTapRaw}>
                        TAP
                    </button>

                    <div className="text-center">
                        <div className="text-5xl font-bold text-primary tabular-nums">{taps}</div>
                        <div className="text-xs text-muted uppercase tracking-widest mt-1">Server {serverTaps}</div>
                    </div>
                </div>
            )}

            {phase === 'submitting' && (
                <div className="text-center relative z-10">
                    <div className="spinner mb-4 w-12 h-12 border-4 border-primary border-t-transparent rounded-full animate-spin mx-auto" />
                    <h2 className="text-xl font-bold uppercase tracking-widest">Finalizing Score</h2>
                </div>
            )}
        </div>
    );
}

export default function WarPage() {
    return (
        <Suspense fallback={<div className="container justify-center items-center text-primary font-mono">LOADING...</div>}>
            <WarContent />
        </Suspense>
    );
}
