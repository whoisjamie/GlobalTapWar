'use client';

import { Suspense, useEffect, useState, useRef } from 'react';
import Link from 'next/link';
import { fetchAPI } from '@/lib/api';
import { useRouter, useSearchParams } from 'next/navigation';

interface WarMeta {
    war_id: number;
    type: string;
    status: string;
    starts_at: string;
    ends_at: string;
}

interface UserProfile {
    ok: boolean;
    user: {
        username: string;
        user_id: number;
    }
}

function LobbyContent() {
    const [currentWar, setCurrentWar] = useState<WarMeta | null>(null);
    const [nextWar, setNextWar] = useState<WarMeta | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState('');
    const [joining, setJoining] = useState(false);
    const [me, setMe] = useState<{ username: string } | null>(null);
    const [countdownStr, setCountdownStr] = useState('');
    const [timeOffset, setTimeOffset] = useState(0);

    const router = useRouter();
    const searchParams = useSearchParams();
    const groupChatID = searchParams.get('group_chat_id');
    const groupToken = searchParams.get('group_token');
    const pollTimer = useRef<NodeJS.Timeout>();

    useEffect(() => {
        loadData(true);
        initTelegram();
        pollTimer.current = setInterval(() => loadData(false), 2000);
        return () => clearInterval(pollTimer.current);
    }, []);

    // Ticker Logic
    const warRef = useRef<WarMeta | null>(null);
    const offsetRef = useRef<number>(0);

    useEffect(() => { warRef.current = currentWar; }, [currentWar]);
    useEffect(() => { offsetRef.current = timeOffset; }, [timeOffset]);

    useEffect(() => {
        const t = setInterval(() => {
            const war = warRef.current;
            if (!war) { setCountdownStr(''); return; }

            // Adjusted "Now" = Local System Time + Offset
            const now = Date.now() + offsetRef.current;
            const start = new Date(war.starts_at).getTime();
            const end = new Date(war.ends_at).getTime();

            if (war.status === 'scheduled') {
                now < start ? setCountdownStr(formatTime((start - now) / 1000)) : setCountdownStr('00:00');
            } else if (war.status === 'active') {
                now < end ? setCountdownStr(formatTime((end - now) / 1000)) : setCountdownStr('00:00');
            } else { setCountdownStr('--:--'); }
        }, 1000);
        return () => clearInterval(t);
    }, []);

    const initTelegram = () => {
        if (typeof window !== 'undefined' && window.Telegram?.WebApp) {
            window.Telegram.WebApp.ready();
            window.Telegram.WebApp.expand();
            window.Telegram.WebApp.setHeaderColor('#050505');
            window.Telegram.WebApp.setBackgroundColor('#050505');
        }
    };

    const loadData = async (firstLoad: boolean) => {
        try {
            if (firstLoad) setLoading(true);
            const data = await fetchAPI<{ server_time: string; current_war: WarMeta; next_war: WarMeta }>('/war/current');

            // Calculate clock skew (Server Time - Local Time)
            if (data.server_time) {
                const serverTime = new Date(data.server_time).getTime();
                const localTime = Date.now();
                setTimeOffset(serverTime - localTime);
            }

            setCurrentWar(data.current_war || null);
            setNextWar(data.next_war || null);
            if (firstLoad) {
                try {
                    const p = await fetchAPI<UserProfile>('/user/me');
                    if (p.ok) setMe(p.user);
                } catch { }
            }
        } catch (err: any) {
            if (firstLoad) setError(err.message || 'Network error');
        } finally {
            if (firstLoad) setLoading(false);
        }
    };

    const formatTime = (s: number) => {
        if (s < 0) s = 0;
        const m = Math.floor(s / 60);
        const sInt = Math.floor(s % 60);
        return `${m.toString().padStart(2, '0')}:${sInt.toString().padStart(2, '0')}`;
    };

    const handleJoin = async () => {
        if (!currentWar) return;
        setJoining(true);
        try {
            await fetchAPI('/war/join', {
                method: 'POST',
                body: JSON.stringify({
                    war_id: currentWar.war_id,
                    group_chat_id: groupChatID ? Number(groupChatID) : undefined,
                    group_token: groupToken || undefined,
                }),
            });
            const groupQuery = groupChatID && groupToken ? `&group_chat_id=${groupChatID}&group_token=${encodeURIComponent(groupToken)}` : '';
            router.push(`/war?war_id=${currentWar.war_id}${groupQuery}`);
        } catch (err: any) {
            // if already joined, just go
            if (err.error === 'already_joined') {
                const groupQuery = groupChatID && groupToken ? `&group_chat_id=${groupChatID}&group_token=${encodeURIComponent(groupToken)}` : '';
                router.push(`/war?war_id=${currentWar.war_id}${groupQuery}`);
            } else {
                setError(err.message || 'Cannot join');
            }
        } finally { setJoining(false); }
    };

    if (loading) return <div className="container justify-center items-center text-muted font-mono tracking-widest">INITIALIZING...</div>;

    const statusLabel = currentWar?.status === 'active' ? 'WAR IN PROGRESS' : 'NEXT WAR STARTS IN';
    const isLive = currentWar?.status === 'active';

    return (
        <div className="container">
            {/* Header */}
            <div className="flex justify-between items-center mb-8 pt-4">
                <div className="flex items-center gap-2">
                    <div className="w-8 h-8 rounded-full bg-primary flex items-center justify-center text-black font-bold">G</div>
                    <span className="font-bold tracking-wide uppercase text-sm">Global Tap War</span>
                </div>
                {me ? (
                    <Link href="/profile" className="flex items-center gap-2 px-3 py-1 rounded-full bg-[#111] border border-[#222]">
                        <span className="w-2 h-2 rounded-full bg-primary"></span>
                        <span className="text-xs font-mono">{me.username}</span>
                    </Link>
                ) : (
                    <Link href="/debug" className="text-xs text-muted hover:text-primary">LOGIN</Link>
                )}
            </div>

            {error && <div className="error-banner">{error}</div>}

            {/* Main Hero Card */}
            <div className="card text-center py-8 relative overflow-hidden">
                {/* Glow effect behind */}
                <div className="absolute top-1/2 left-1/2 -translate-x-1/2 -translate-y-1/2 w-32 h-32 bg-primary blur-[80px] opacity-20 pointer-events-none"></div>

                <div className="relative z-10">
                    <div className="flex justify-center mb-4">
                        {isLive ? (
                            <span className="badge badge-live">● Live Match</span>
                        ) : (
                            <span className="badge badge-primary">Season 12</span>
                        )}
                    </div>

                    <h3 className="text-sm text-muted mb-2 tracking-widest uppercase">{statusLabel}</h3>
                    <div className="text-display font-mono font-bold text-white tabular-nums mb-6">
                        {countdownStr || '--:--'}
                    </div>

                    <div className="flex justify-center mb-8">
                        <div className="px-3 py-1 bg-[#222] rounded-full border border-[#333] text-xs text-muted flex items-center gap-2">
                            <span className="w-2 h-2 bg-primary rounded-full animate-pulse"></span>
                            {Math.floor(Math.random() * 5000) + 12000} PLAYERS ONLINE
                        </div>
                    </div>

                    <button
                        onClick={handleJoin}
                        disabled={!currentWar || currentWar.status !== 'scheduled' || joining}
                        className="btn max-w-[280px] mx-auto shadow-lg shadow-primary/20 disabled:opacity-50 disabled:cursor-not-allowed"
                    >
                        {joining ? 'ENTERING...' : (
                            currentWar?.status === 'active' ? 'LOCKED (IN PROGRESS)' :
                                currentWar?.status === 'scheduled' ? 'JOIN FREE WAR' :
                                    'WAR ENDED'
                        )}
                    </button>
                    <p className="text-xs text-muted mt-3">Free entry • Global Ranking</p>
                </div>
            </div>

            {/* Secondary Cards */}
            <div className="grid grid-cols-1 gap-4">
                {nextWar && (
                    <div className="card flex items-center justify-between p-4">
                        <div className="flex flex-col">
                            <span className="text-xs text-muted uppercase">Up Next</span>
                            <span className="font-bold">Global Skirmish</span>
                        </div>
                        <div className="text-right">
                            <span className="text-xs text-muted block">Starts at</span>
                            <span className="font-mono text-sm">{new Date(nextWar.starts_at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</span>
                        </div>
                    </div>
                )}

                {currentWar && (
                    <Link
                        href={`/leaderboard?war_id=${currentWar.war_id}`}
                        className="card flex items-center justify-between p-4 group cursor-pointer hover:border-primary/50 transition-colors"
                    >
                        <div className="flex flex-col">
                            <span className="text-xs text-muted uppercase mb-1">Top Agents</span>
                            <div className="flex -space-x-2">
                                {[1, 2, 3].map(i => (
                                    <div
                                        key={i}
                                        className="w-8 h-8 rounded-full bg-[#222] border border-[#111] flex items-center justify-center text-xs font-bold text-muted"
                                    >
                                        #{i}
                                    </div>
                                ))}
                                <div className="w-8 h-8 rounded-full bg-[#111] border border-[#222] flex items-center justify-center text-xs text-muted">
                                    +
                                </div>
                            </div>
                        </div>
                        <div className="text-primary group-hover:translate-x-1 transition-transform">→</div>
                    </Link>
                )}
            </div>
        </div>
    );
}

export default function LobbyPage() {
    return (
        <Suspense fallback={<div className="container justify-center items-center text-primary font-mono">LOADING LOBBY...</div>}>
            <LobbyContent />
        </Suspense>
    );
}
