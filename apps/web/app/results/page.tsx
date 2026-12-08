'use client';

import { Suspense } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';

function ResultsContent() {
    const searchParams = useSearchParams();
    const warId = searchParams.get('war_id');
    const taps = searchParams.get('taps');
    const rank = searchParams.get('rank');
    const msg = searchParams.get('msg');
    const groupChatID = searchParams.get('group_chat_id');

    return (
        <div className="container justify-center text-center relative overflow-hidden">

            {/* Background Effects */}
            <div className="absolute top-0 left-0 w-full h-full bg-[url('/grid.png')] opacity-10 pointer-events-none"></div>
            <div className="absolute top-1/4 left-1/2 -translate-x-1/2 w-64 h-64 bg-accent blur-[100px] opacity-20 pointer-events-none"></div>

            <div className="relative z-10">
                <h1 className="text-sm font-bold uppercase tracking-[0.2em] text-muted mb-8">Mission Report</h1>

                {msg && (
                    <div className="mb-8 p-3 bg-warning/10 border border-warning/30 text-warning rounded-lg text-sm font-bold">
                        {msg === 'already_submitted' ? '⚠ ALREADY SUBMITTED' : msg}
                    </div>
                )}

                <div className="space-y-4 mb-12">
                    <div className="card p-6 border-primary/50 bg-[#111]/80 backdrop-blur-md">
                        <div className="text-xs text-primary uppercase tracking-widest mb-2">Global Rank</div>
                        <div className="text-6xl font-black font-mono text-white tracking-tighter">
                            {rank && rank !== '0' ? <span className="text-white">#{rank}</span> : <span className="text-muted text-4xl">PENDING</span>}
                        </div>
                    </div>

                    <div className="flex gap-4">
                        <div className="card flex-1 p-4 mb-0 bg-[#111]/50">
                            <div className="text-xs text-muted uppercase mb-1">Taps</div>
                            <div className="text-2xl font-mono font-bold text-white">{taps || 0}</div>
                        </div>
                        <div className="card flex-1 p-4 mb-0 bg-[#111]/50">
                            <div className="text-xs text-muted uppercase mb-1">War ID</div>
                            <div className="text-2xl font-mono font-bold text-white">#{warId}</div>
                        </div>
                    </div>
                </div>

                <div className="flex flex-col gap-3 max-w-xs mx-auto w-full">
                    <Link href={`/leaderboard?war_id=${warId}${groupChatID ? `&group_id=${groupChatID}` : ''}`} className="btn">
                        View Full Ranking
                    </Link>
                    <Link href="/" className="btn btn-secondary">
                        Return to Base
                    </Link>
                </div>
            </div>
        </div>
    );
}

export default function ResultsPage() {
    return (
        <Suspense fallback={<div className="container justify-center items-center text-primary font-mono">LOADING RESULTS...</div>}>
            <ResultsContent />
        </Suspense>
    );
}
