/**
 * Copyright 2026 Jimmy Ma
 * SPDX-License-Identifier: MIT
 */

import { useState, useEffect, useRef, useCallback } from 'preact/hooks';
import { Button } from './ui/Button';
import { Heading } from './ui/Heading';
import { Text } from './ui/Text';
import { Row } from './ui/Row';
import { Input } from './ui/Input';
import { Bug, Trophy, Target, Zap } from 'lucide-preact';

interface WhacAMoleProps {
  onGameOver?: (score: number) => void;
}

interface ScoreEntry {
  name: string;
  score: number;
  date: string;
  timestamp: number;
}

const LEADERBOARD_KEY = 'whac-a-mole-leaderboard';

export function WhacAMole({ onGameOver }: WhacAMoleProps) {
  const [score, setScore] = useState(0);
  const [hits, setHits] = useState(0);
  const [misses, setMisses] = useState(0);
  const [totalReactionTime, setTotalReactionTime] = useState(0);
  const [timeLeft, setTimeLeft] = useState(30);
  const [gameState, setGameState] = useState<'idle' | 'playing' | 'gameOver'>('idle');
  const [activeMole, setActiveMole] = useState<number | null>(null);
  const [lastMole, setLastMole] = useState<number | null>(null);
  const [moleAppearTime, setMoleAppearTime] = useState<number | null>(null);
  const [leaderboard, setLeaderboard] = useState<ScoreEntry[]>([]);
  const [playerName, setPlayerName] = useState(localStorage.getItem('whac-player-name') || '');
  const [isHighScore, setIsHighScore] = useState(false);
  const [hasSaved, setHasSaved] = useState(false);

  const timerRef = useRef<number | null>(null);
  const moleRef = useRef<number | null>(null);
  const lastMoleClearRef = useRef<number | null>(null);

  useEffect(() => {
    const saved = localStorage.getItem(LEADERBOARD_KEY);
    if (saved) {
      try {
        setLeaderboard(JSON.parse(saved));
      } catch (e) {
        console.error('Failed to parse leaderboard', e);
      }
    }
  }, []);

  const startGame = useCallback(() => {
    setScore(0);
    setHits(0);
    setMisses(0);
    setTotalReactionTime(0);
    setTimeLeft(30);
    setGameState('playing');
    setActiveMole(null);
    setLastMole(null);
    setMoleAppearTime(null);
    setIsHighScore(false);
    setHasSaved(false);
  }, []);

  const whackMole = (index: number) => {
    if (gameState !== 'playing') return;

    if (index === activeMole || index === lastMole) {
      const now = Date.now();
      const appearTime = moleAppearTime;
      if (appearTime) {
        setTotalReactionTime((t) => t + (now - appearTime));
      }
      setScore((s) => s + 1);
      setHits((h) => h + 1);

      setActiveMole(null);
      setLastMole(null);
      if (lastMoleClearRef.current) {
        window.clearTimeout(lastMoleClearRef.current);
        lastMoleClearRef.current = null;
      }
    } else {
      setMisses((m) => m + 1);
    }
  };

  useEffect(() => {
    if (gameState === 'playing') {
      timerRef.current = window.setInterval(() => {
        setTimeLeft((t) => {
          if (t <= 1) {
            setGameState('gameOver');
            return 0;
          }
          return t - 1;
        });
      }, 1000);

      const moveMole = () => {
        setActiveMole((prev) => {
          if (prev !== null) {
            setLastMole(prev);
            if (lastMoleClearRef.current) window.clearTimeout(lastMoleClearRef.current);
            lastMoleClearRef.current = window.setTimeout(() => {
              setLastMole(null);
              lastMoleClearRef.current = null;
            }, 100);
          }
          return null;
        });

        const nextMole = Math.floor(Math.random() * 9);
        setActiveMole(nextMole);
        setMoleAppearTime(Date.now());
        const nextDelay = Math.max(400, 1000 - score * 20);
        moleRef.current = window.setTimeout(moveMole, nextDelay);
      };

      moveMole();
    } else {
      if (timerRef.current) window.clearInterval(timerRef.current);
      if (moleRef.current) window.clearTimeout(moleRef.current);
      if (lastMoleClearRef.current) window.clearTimeout(lastMoleClearRef.current);
    }

    return () => {
      if (timerRef.current) window.clearInterval(timerRef.current);
      if (moleRef.current) window.clearTimeout(moleRef.current);
      if (lastMoleClearRef.current) window.clearTimeout(lastMoleClearRef.current);
    };
  }, [gameState, score]);

  useEffect(() => {
    if (gameState === 'gameOver') {
      const isTopTen = leaderboard.length < 10 || score > (leaderboard[9]?.score || 0);
      if (isTopTen && score > 0) {
        setIsHighScore(true);
      }
      if (onGameOver) onGameOver(score);
    }
  }, [gameState, score, leaderboard, onGameOver]);

  const saveScore = () => {
    if (hasSaved) return;

    const now = new Date();
    const newEntry: ScoreEntry = {
      name: playerName.trim() || 'Anonymous',
      score,
      date:
        now.toLocaleDateString() +
        ' ' +
        now.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }),
      timestamp: now.getTime(),
    };
    const newLeaderboard = [...leaderboard, newEntry]
      .sort((a, b) => b.score - a.score || b.timestamp - a.timestamp)
      .slice(0, 10);

    setLeaderboard(newLeaderboard);
    localStorage.setItem(LEADERBOARD_KEY, JSON.stringify(newLeaderboard));
    localStorage.setItem('whac-player-name', playerName.trim());
    setHasSaved(true);
    setIsHighScore(false);
    setGameState('idle');
  };

  const totalAttempts = hits + misses;
  const accuracy = totalAttempts > 0 ? Math.round((hits / totalAttempts) * 100) : 0;
  const avgReaction = hits > 0 ? Math.round(totalReactionTime / hits) : 0;

  return (
    <div className="game">
      {gameState === 'playing' ? (
        <>
          <div className="game-hud">
            <Row justify="between" className="game-hud-row">
              <div className="game-hud-left">
                <Text muted className="text-size-sm">
                  Score
                </Text>
                <Text className="game-stat">{score}</Text>
              </div>
              <div className="game-hud-center">
                <Text muted className="text-size-sm">
                  Time
                </Text>
                <Text className={`game-stat ${timeLeft < 10 ? 'game-stat-urgent' : ''}`}>
                  {timeLeft}s
                </Text>
              </div>
              <div className="game-hud-right">
                <Text muted className="text-size-sm">
                  Accuracy
                </Text>
                <Text className="game-stat">{accuracy}%</Text>
              </div>
            </Row>
          </div>

          <div className="game-board">
            {Array.from({ length: 9 }).map((_, i) => (
              <div key={i} className="game-hole" onClick={() => whackMole(i)}>
                <div
                  className={`game-mole ${activeMole === i ? 'game-mole-up' : 'game-mole-down'}`}
                >
                  <div className="game-mole-face">
                    <Bug size={28} className="game-mole-icon" />
                  </div>
                </div>
                <div className="game-hole-rim" />
              </div>
            ))}
          </div>
          <Button variant="ghost" onClick={() => setGameState('idle')}>
            Quit
          </Button>
        </>
      ) : gameState === 'gameOver' ? (
        <div className="game-screen game-screen-enter">
          <div className="game-heading">
            <Heading level={1} className="game-over-title">
              Game Over!
            </Heading>
            <Text muted className="text-size-lg">
              You squashed {score} bugs!
            </Text>
          </div>

          <div className="game-results">
            <div className="game-result">
              <Target className="game-result-accuracy" size={20} />
              <Text muted className="text-size-sm">
                Accuracy
              </Text>
              <Text className="text-size-xl text-bold">{accuracy}%</Text>
            </div>
            <div className="game-result">
              <Zap className="game-result-reaction" size={20} />
              <Text muted className="text-size-sm">
                Reaction
              </Text>
              <Text className="text-size-xl text-bold">{avgReaction}ms</Text>
            </div>
          </div>

          {isHighScore ? (
            <div className="game-highscore">
              <Row items="center" gap={2}>
                <Trophy className="game-trophy" size={20} />
                <Text className="game-highscore-title">New High Score!</Text>
              </Row>
              <div className="game-highscore-form">
                <Input
                  placeholder="Enter your name"
                  value={playerName}
                  onValueChange={setPlayerName}
                  className="game-name"
                />
                <Button onClick={saveScore} disabled={hasSaved}>
                  Save
                </Button>
              </div>
            </div>
          ) : (
            <div className="game-choices">
              <Button onClick={startGame} className="game-action">
                Play Again
              </Button>
              <Button variant="ghost" onClick={() => setGameState('idle')} className="game-action">
                Leaderboard
              </Button>
            </div>
          )}
        </div>
      ) : (
        <div className="game-screen">
          <div className="game-heading">
            <div className="game-logo">
              <Bug size={40} className="game-mole-icon" />
            </div>
            <Heading level={2}>Whac-A-Mole</Heading>
            <Text muted>Squash as many bugs as you can in 30 seconds!</Text>
          </div>

          <div className="game-board-section">
            <Row items="center" gap={2} className="game-board-heading">
              <Trophy size={18} className="game-trophy" />
              <Heading level={3} noMargin>
                Top 10 Leaderboard
              </Heading>
            </Row>
            <div className="leaderboard">
              <div className="leaderboard-scroll">
                <table className="leaderboard-table">
                  <thead className="leaderboard-head">
                    <tr>
                      <th className="leaderboard-heading">Rank</th>
                      <th className="leaderboard-heading">Name</th>
                      <th className="leaderboard-heading leaderboard-number">Score</th>
                    </tr>
                  </thead>
                  <tbody>
                    {leaderboard.length > 0 ? (
                      leaderboard.map((entry, i) => (
                        <tr key={i} className="leaderboard-row">
                          <td className="leaderboard-cell leaderboard-rank">
                            <div className="leaderboard-position">
                              <span>#{i + 1}</span>
                              <span className="leaderboard-date">{entry.date}</span>
                            </div>
                          </td>
                          <td className="leaderboard-cell leaderboard-name">{entry.name}</td>
                          <td className="leaderboard-cell leaderboard-score">{entry.score}</td>
                        </tr>
                      ))
                    ) : (
                      <tr>
                        <td colSpan={3} className="leaderboard-empty">
                          <Text muted>No high scores yet. Be the first!</Text>
                        </td>
                      </tr>
                    )}
                  </tbody>
                </table>
              </div>
            </div>
          </div>

          <Button onClick={startGame} className="game-action">
            Start Game
          </Button>
        </div>
      )}
    </div>
  );
}
