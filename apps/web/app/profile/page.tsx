'use client';

import { useEffect, useState } from 'react';
import { fetchAPI } from '@/lib/api';
import Link from 'next/link';

interface UserProfile {
    user: {
        username: string;
        user_id: number;
        first_seen_at: string;
        is_shadow_banned: boolean;
    },
    stats: {
        total_wars: number;
        total_taps: number;
        best_rank: number;
        average_taps: number;
        last_war_taps: number;
        season_xp: number;
        streak_days: number;
        credits: number;
        rank_tier: string;
    },
    entitlements: Array<{
        type: string;
        expires_at?: string;
    }>,
    recent_results: Array<{
        war_id: number;
        taps: number;
        rank: number;
        created_at: string;
    }>
}

export default function ProfilePage() {
    const [profile, setProfile] = useState<UserProfile | null>(null);
    const [loading, setLoading] = useState(true);

    useEffect(() => { loadData(); }, []);

    const loadData = async () => {
        try {
            const res = await fetchAPI<UserProfile>('/user/me');
            setProfile(res);
        } catch {
            setProfile(null);
        } finally { setLoading(false); }
    };

    if (loading) return <div className="container justify-center items-center text-primary font-mono tracking-widest animate-pulse">LOADING PROFILE...</div>;
    if (!profile) return <div className="container justify-center items-center"><Link href="/debug" className="btn">Connect Telegram</Link></div>;

    const { user, recent_results } = profile;

    const stats = profile.stats;
    const totalTaps = stats?.total_taps || recent_results.reduce((acc, r) => acc + r.taps, 0);
    const level = Math.max(1, Math.floor((stats?.season_xp || 0) / 250) + 1);
    const progress = Math.min(100, Math.round(((stats?.season_xp || 0) % 250) / 2.5));
    const activePass = profile.entitlements.some((e) => e.type === 'pass_24h');

    return (
        <div className="container bg-black min-h-screen pb-20">
            {/* Header */}
            <div className="flex justify-between items-center py-4 mb-4">
                <Link href="/" className="font-bold text-sm tracking-widest flex items-center gap-2">
                    <span className="text-primary text-xl">⚡</span> GLOBAL TAP WAR
                </Link>
                <div className="flex gap-4">
                    <Link href="/leaderboard" className="bg-[#1a1a1a] p-2 rounded-lg text-xs font-bold text-muted hover:text-white flex items-center gap-1">
                        📊 Leaderboard
                    </Link>
                    <button className="bg-[#1a1a1a] w-8 h-8 rounded-lg text-muted hover:text-white">⚙</button>
                </div>
            </div>

            {/* Profile Hero */}
            <div className="card bg-gradient-to-b from-green-900/10 to-[#111] border-green-900/30 p-8 text-center relative overflow-hidden">
                <div className="relative inline-block mb-4">
                    <div className="w-24 h-24 rounded-full p-1 bg-gradient-to-tr from-primary to-blue-500 shadow-[0_0_30px_rgba(0,255,157,0.3)]">
                        <div className="w-full h-full rounded-full bg-[#111] flex items-center justify-center text-4xl text-white font-bold uppercase">
                            {user.username.slice(0, 1)}
                        </div>
                    </div>
                    <div className="absolute bottom-0 right-0 w-8 h-8 bg-[#222] rounded-full border border-[#333] flex items-center justify-center text-xs cursor-pointer hover:bg-primary hover:text-black">✎</div>
                </div>

                <h1 className="text-2xl font-bold text-white mb-1">{user.username}</h1>
                <div className="inline-block px-3 py-1 rounded bg-green-900/50 text-primary text-[10px] font-bold uppercase tracking-wider mb-6 border border-green-800">
                    {stats?.rank_tier || 'Bronze'} Duelist
                </div>

                {/* Level Bar */}
                <div className="flex items-end justify-between px-4 mb-1">
                    <span className="text-3xl font-mono font-bold text-white">Lvl {level}</span>
                    <span className="text-xs text-primary font-bold">{stats?.season_xp || 0} XP</span>
                </div>
                <div className="h-2 w-full bg-[#222] rounded-full overflow-hidden mx-auto mb-2">
                    <div className="h-full bg-primary shadow-[0_0_10px_var(--primary)]" style={{ width: `${progress}%` }}></div>
                </div>
                <div className="text-xs text-muted">{stats?.streak_days || 0} day streak • {stats?.total_wars || 0} wars played</div>
            </div>

            {/* Status Grid */}
            <div className="grid grid-cols-1 gap-4 mb-6">
                <div className="card p-0 overflow-hidden flex flex-col justify-between">
                    <div className="p-4 flex items-center justify-between border-b border-[#222] bg-[#151515]">
                        <div className="flex items-center gap-3">
                            <span className="text-primary text-xl">⚡</span>
                            <div>
                                <div className="text-[10px] uppercase text-muted font-bold">Attempts</div>
                                <div className="font-bold">{stats?.credits || 0} Tickets</div>
                            </div>
                        </div>
                        <button className="w-8 h-8 rounded bg-[#222] text-muted hover:text-white font-bold">+</button>
                    </div>
                    <div className="p-4 flex items-center justify-between bg-[#111]">
                        <div className="flex items-center gap-3">
                            <span className="text-warning text-xl">🎖</span>
                            <div>
                                <div className="text-[10px] uppercase text-muted font-bold">Battle Pass</div>
                                <div className="font-bold text-warning">{activePass ? '24H Pass Active' : 'No Active Pass'}</div>
                            </div>
                        </div>
                        <div className="text-xs text-muted font-mono">{profile.entitlements.length} perks</div>
                    </div>
                </div>
            </div>

            {/* Season Stats */}
            <h3 className="text-xs text-muted font-bold uppercase tracking-widest mb-3 pl-1">Season Stats</h3>
            <div className="grid grid-cols-2 gap-3 mb-6">
                <div className="card p-4 flex flex-col justify-between bg-[#111] border-[#222]">
                    <div className="text-[10px] text-muted uppercase font-bold mb-2">Best Rank</div>
                    <div className="flex items-center justify-between">
                        <span className="text-xl font-bold text-white">{stats?.best_rank ? `#${stats.best_rank}` : 'Unranked'}</span>
                        <span className="text-primary text-lg">★</span>
                    </div>
                </div>
                <div className="card p-4 flex flex-col justify-between bg-[#1a1a1a] border-none">
                    <div className="flex justify-between mb-2">
                        <div className="flex flex-col">
                            <span className="text-[10px] text-muted uppercase font-bold">Win Rate</span>
                            <span className="text-xl font-bold text-primary">{Math.round(stats?.average_taps || 0)}</span>
                        </div>
                        <div className="flex flex-col text-right">
                            <span className="text-[10px] text-muted uppercase font-bold">Wars</span>
                            <span className="text-xl font-bold text-white">{stats?.total_wars || 0}</span>
                        </div>
                    </div>
                </div>
                <div className="col-span-2 card p-4 flex items-center justify-between bg-[#111] border-[#222]">
                    <div>
                        <div className="text-[10px] text-muted uppercase font-bold mb-1">Total Taps</div>
                        <div className="text-3xl font-mono font-bold text-white tracking-tight">{totalTaps.toLocaleString()}</div>
                    </div>
                    <div className="bg-green-900/20 px-2 py-1 rounded text-[10px] font-bold text-primary border border-green-900/50">{stats?.last_war_taps || 0} last war</div>
                </div>
            </div>

            {/* Recent Performance Chart (Visual Only) */}
            <div className="card p-5 mb-8 bg-[#111] border-[#222]">
                <div className="flex justify-between items-center mb-6">
                    <h3 className="text-sm font-bold uppercase tracking-wide text-gray-400">Recent Performance</h3>
                    <div className="text-[10px] px-2 py-1 bg-[#222] rounded text-muted">Last 10 Matches</div>
                </div>
                <div className="flex items-end justify-between h-24 gap-2">
                    {(recent_results.length ? recent_results : [{ taps: 1, war_id: 0, rank: 0, created_at: '' }]).slice(0, 8).reverse().map((r, i) => (
                        <div key={`${r.war_id}-${i}`} className={`flex-1 rounded-t-sm ${i > 4 ? 'bg-primary shadow-[0_0_10px_rgba(0,255,157,0.3)]' : 'bg-[#333]'}`} style={{ height: `${Math.max(8, Math.min(100, r.taps))}%` }}></div>
                    ))}
                </div>
                <div className="flex justify-between mt-2 text-[10px] text-muted uppercase font-bold">
                    <span>Older</span>
                    <span>Recent</span>
                </div>
            </div>

            {/* Bottom Actions */}
            <div className="mt-auto grid grid-cols-2 gap-4 pb-4">
                <Link href="/shop" className="btn bg-gradient-to-r from-primary to-green-400 border-none text-black shadow-lg shadow-primary/20 flex flex-col items-center justify-center py-4 h-auto">
                    <span className="text-xs font-bold uppercase mb-0">Get Premium</span>
                    <span className="text-lg font-black uppercase tracking-tight">BUY PASS</span>
                </Link>
                <button className="btn btn-secondary border-[#333] bg-[#111] flex flex-col items-center justify-center py-4 h-auto">
                    <span className="text-xs font-bold uppercase text-muted mb-0">Store</span>
                    <span className="text-lg font-bold text-white uppercase tracking-tight">Cosmetics</span>
                </button>
            </div>

            <div className="text-center text-[10px] text-muted uppercase tracking-widest opacity-50">
                © 2024 Global Tap War
            </div>
        </div>
    );
}
