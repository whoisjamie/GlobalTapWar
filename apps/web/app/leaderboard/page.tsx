'use client';

import { Suspense, useEffect, useState, useRef } from 'react';
import { useSearchParams } from 'next/navigation';
import Link from 'next/link';
import { fetchAPI } from '@/lib/api';

// --- Types ---
interface LeaderboardItem {
    rank: number;
    user_id: string;
    taps: number;
}

interface LeaderboardResp {
    war_id: number;
    total_players: number;
    items: LeaderboardItem[];
    me: LeaderboardItem | null;
}

// --- Helpers ---
const shortenUserId = (id: string) => {
    if (id.length <= 8) return id;
    return `${id.slice(0, 4)}…${id.slice(-4)}`;
};

function LeaderboardContent() {
    const searchParams = useSearchParams();
    const warId = searchParams.get('war_id');
    const groupId = searchParams.get('group_id') || searchParams.get('group_chat_id');

    // Enforce limit bounds (1..100), default 50
    const rawLimit = Number(searchParams.get('limit') || '50');
    const limit = Math.min(100, Math.max(1, Number.isFinite(rawLimit) ? rawLimit : 50));

    const [data, setData] = useState<LeaderboardResp | null>(null);
    const [loading, setLoading] = useState(true);
    const [error, setError] = useState<string | null>(null);
    const intervalRef = useRef<NodeJS.Timeout | null>(null);

    // Initial Load + Polling
    useEffect(() => {
        if (!warId) return;

        const fetchData = async (isFirstLoad = false) => {
            try {
                const groupQuery = groupId ? `&group_id=${groupId}` : '';
                const res = await fetchAPI<LeaderboardResp>(`/war/${warId}/leaderboard?limit=${limit}${groupQuery}`);
                // Only overwrite if successful
                if (res) {
                    setData(res);
                    if (isFirstLoad) setError(null);
                }
            } catch (e) {
                // Only show visible error if we have no data yet
                if (isFirstLoad) {
                    setError('Failed to load leaderboard.');
                }
                // Do not spam console on polling errors
            } finally {
                if (isFirstLoad) setLoading(false);
            }
        };

        // Fetch immediately
        fetchData(true);

        // Poll every 2s
        intervalRef.current = setInterval(() => fetchData(false), 2000);

        return () => {
            if (intervalRef.current) clearInterval(intervalRef.current);
        };
    }, [warId, limit, groupId]);

    // Missing War ID
    if (!warId) {
        return (
            <div className="container justify-center items-center text-center">
                <div className="error-banner mb-4">Missing War ID</div>
                <Link href="/" className="btn w-auto px-6">Back to Lobby</Link>
            </div>
        );
    }

    // Loading Skeleton (First Paint Only)
    if (loading) {
        return (
            <div className="container">
                <div className="h-8 w-48 bg-[#222] rounded mb-2 mx-auto animate-pulse mt-8" />
                <div className="h-4 w-32 bg-[#222] rounded mb-8 mx-auto animate-pulse" />

                <div className="flex flex-col gap-2">
                    {[1, 2, 3, 4, 5].map(i => (
                        <div key={i} className="h-16 bg-[#222] rounded-xl animate-pulse" />
                    ))}
                </div>
            </div>
        );
    }

    // Error State
    if (error && !data) {
        return (
            <div className="container justify-center items-center text-center">
                <div className="error-banner mb-4">{error}</div>
                <Link href="/" className="btn w-auto px-6">Back to Lobby</Link>
            </div>
        );
    }

    return (
        <div className="container pb-32">
            {/* Header */}
            <div className="text-center pt-6 mb-6">
                <h1 className="text-lg font-bold uppercase tracking-wider">Leaderboard</h1>
                <div className="text-[10px] text-muted font-mono uppercase tracking-widest">
                    War #{data?.war_id} • {data?.total_players?.toLocaleString()} Players {groupId ? '• Group' : ''}
                </div>
            </div>

            {/* List */}
            <div className="flex flex-col relative z-10">
                {data?.items.map((item) => {
                    const isMe = data.me && data.me.user_id === item.user_id;

                    return (
                        <div
                            key={item.user_id}
                            className={`card mb-2 flex items-center justify-between ${isMe ? '!border-primary !bg-green-900/10' : ''
                                }`}
                        >
                            <div className="flex items-center gap-4">
                                <span className={`font-mono font-bold w-6 text-center text-lg ${item.rank === 1 ? 'text-yellow-400' :
                                        item.rank === 2 ? 'text-gray-300' :
                                            item.rank === 3 ? 'text-orange-600' : 'text-muted'
                                    }`}>
                                    {item.rank <= 3 ? ['🥇', '🥈', '🥉'][item.rank - 1] : `#${item.rank}`}
                                </span>
                                <div className="flex flex-col">
                                    <span className={`font-bold text-sm ${isMe ? 'text-primary' : 'text-main'}`}>
                                        Agent {shortenUserId(item.user_id)}
                                    </span>
                                    {isMe && <span className="text-[9px] text-primary uppercase font-bold tracking-wider">You</span>}
                                </div>
                            </div>
                            <span className="font-mono text-xl font-bold tracking-tight tabular-nums">{item.taps.toLocaleString()}</span>
                        </div>
                    );
                })}

                {data?.items.length === 0 && (
                    <div className="text-center py-10 text-muted">No players yet. Be the first!</div>
                )}
            </div>

            {/* Bottom Actions */}
            <div className="fixed bottom-0 left-0 right-0 p-4 bg-gradient-to-t from-black via-black to-transparent z-40">
                <div className="max-w-[480px] mx-auto grid grid-cols-2 gap-4">
                    <Link href="/" className="btn">Back to Lobby</Link>
                    <Link href="/" className="btn btn-secondary">Play</Link>
                </div>
            </div>

            {/* Me Sticky Footer (Floating above buttons) */}
            {data?.me && (
                <div className="fixed bottom-20 left-0 right-0 px-4 z-50 pointer-events-none">
                    <div className="max-w-[480px] mx-auto card flex items-center justify-between !border-primary shadow-[0_0_20px_rgba(0,255,157,0.15)] relative overflow-hidden mb-0 py-3 pointer-events-auto bg-[#1a1a1a]">
                        <div className="absolute top-0 left-0 w-1 h-full bg-primary"></div>

                        <div className="flex items-center gap-4 pl-2">
                            <div className="bg-[#222] w-8 h-8 rounded flex items-center justify-center font-mono font-bold text-white border border-[#333]">
                                #{data.me.rank}
                            </div>
                            <div className="flex flex-col">
                                <span className="font-bold text-sm text-white">YOUR RANK</span>
                            </div>
                        </div>
                        <span className="font-mono text-xl font-black text-primary tabular-nums">{data.me.taps.toLocaleString()}</span>
                    </div>
                </div>
            )}
        </div>
    );
}

export default function LeaderboardPage() {
    return (
        <Suspense fallback={<div className="container justify-center items-center text-primary font-mono">LOADING LEADERBOARD...</div>}>
            <LeaderboardContent />
        </Suspense>
    );
}
