import { getConfig } from '@/lib/config';
import { useAuthStore } from '@/store/auth';
import axios from 'axios';
import React from 'react';
import { createContext, useContext, useEffect, useMemo, useRef, useState } from 'react';
import { io, Socket } from 'socket.io-client';
import { useLocation } from 'react-router-dom';
import { heartbeatEvent, subscribeToRoom, workspaceRoom } from '@/lib/socket-rooms';
import { refreshSocketTokens } from '@/lib/socket-token-refresh';
import { workspaceIdFromPathname } from '@/lib/workspace-path';

export const WebSocketStatus = {
	CONNECTING: 'connecting',
	CONNECTED: 'connected',
	DISCONNECTED: 'disconnected',
} as const;

export type WebSocketStatus = (typeof WebSocketStatus)[keyof typeof WebSocketStatus];

interface WebSocketContextType {
	socket: Socket | null;
	status: WebSocketStatus;
}

const WebSocketContext = createContext<WebSocketContextType>({
	socket: null,
	status: WebSocketStatus.CONNECTING,
});

const apiUrl = getConfig().API_URL


const noop = () => {};

// How long the socket waits to try a refresh again after one got no answer
const REFRESH_RETRY_MS = 10_000;

export const WebSocketProvider = ({
	children,
}: {
	children: React.ReactNode;
}) => {
	const [socket, setSocket] = useState<Socket | null>(null);
	const [status, setStatus] = useState<WebSocketStatus>(
		WebSocketStatus.CONNECTING,
	);

  const token = useAuthStore((state) => state.accessToken);
  // Track if refresh has been attempted
  const refreshAttemptedRef = React.useRef(false);

	useEffect(() => {

		if (!token) {
			setStatus(WebSocketStatus.DISCONNECTED);
      refreshAttemptedRef.current = false;
			return noop;
		}

		// Set when this run of the effect is over, so that a refresh that was under way does not act
		let cancelled = false;
		let retryTimer: ReturnType<typeof setTimeout> | undefined;

		const newSocket = io(apiUrl, {
			transports: ['websocket'],
			// The server reads the token from the auth payload, not the query string,
			// which proxies write to their access logs
			auth: { token },
		});

		newSocket.on('connect', () => {
			setStatus(WebSocketStatus.CONNECTED);
			console.log('WebSocket: Connected');
      refreshAttemptedRef.current = false; // Reset on successful connect
		});

		newSocket.on('disconnect', (reason: string, ...rest) => {
			setStatus(WebSocketStatus.DISCONNECTED);
			console.log(`WebSocket: Disconnected ${JSON.stringify([reason, ...rest])}}`);
			// A close with a DISCONNECT packet ("io server disconnect") switches off socket.io-client's
			// own reconnect. Connect again by hand: a session or token that ended is refused as
			// Unauthorized, which the handler below answers with a refresh, or a sign-out.
			if (reason === 'io server disconnect') {
				newSocket.connect();
			}
		});

		// The server closes a socket when its access token expires (the transport closes, reason
		// "transport close"). The client then reconnects by itself with the token it connected
		// with, which the server refuses as Unauthorized, and that lands here: the refresh below
		// gives the effect a new token, and with it a new socket.
		newSocket.on('connect_error', async (args) => {
			// Only try refresh once per effect/token
			if (refreshAttemptedRef.current || !args?.message?.startsWith('Unauthorized')) {
				console.error('WebSocket: Connection error:', args);
				setStatus(WebSocketStatus.DISCONNECTED);
				return;
			}
			refreshAttemptedRef.current = true;

			const outcome = await refreshSocketTokens(useAuthStore.getState().refreshToken, async (refreshToken) => {
				const { data } = await axios.post(
					`${getConfig().API_URL}/api/v1/auth/refresh`,
					{ refreshToken },
					{ headers: { 'Content-Type': 'application/json' } },
				);
				return data?.data;
			});
			// The effect ran again (a new token) or ended (a log out) meanwhile: its answer is stale
			if (cancelled) return;

			if (outcome.kind === 'refreshed') {
				useAuthStore.getState().setTokens(outcome.accessToken, outcome.refreshToken);
				return;
			}
			setStatus(WebSocketStatus.DISCONNECTED);
			if (outcome.kind === 'rejected') {
				console.error('Error refreshing token from WS: the refresh token was turned down');
				useAuthStore.getState().clearTokens();
				return;
			}
			// The tokens may still be good: keep them, and connect (and so refresh) again later
			console.error('Error refreshing token from WS: no answer, trying again later');
			refreshAttemptedRef.current = false;
			retryTimer = setTimeout(() => newSocket.connect(), REFRESH_RETRY_MS);
		});

		setSocket(newSocket);

		return () => {
			cancelled = true;
			clearTimeout(retryTimer);
			newSocket.disconnect();
			setStatus(WebSocketStatus.DISCONNECTED);
      refreshAttemptedRef.current = false;
		};
	}, [token]); // Reconnect if the token changes

	const value = useMemo(() => {
		return { socket, status: status as WebSocketStatus };
	}, [socket, status]);

	return (
		<WebSocketContext.Provider value={value}>
			{children}
		</WebSocketContext.Provider>
	);
};

export const useWebSocket = () => {
  const ctx = useContext(WebSocketContext);
  if (!ctx) throw new Error("useWebSocket must be used within a WebSocketProvider");
  return ctx;
}

/**
 * Subscribes to a socket room's event while the component is mounted. Joins the room when
 * the first subscriber arrives and again after every reconnect, and leaves it when the last
 * one goes, without leaving a room that a re-run of the caller's effect stays in. The handler
 * is read through a ref, so a new callback on each render does not resubscribe. A null room
 * subscribes to nothing.
 */
export const useSocketRoom = <A extends unknown[]>(
  room: string | null | undefined,
  event: string,
  handler: (...args: A) => void,
) => {
  const { socket } = useWebSocket();
  const handlerRef = useRef(handler);

  useEffect(() => {
    handlerRef.current = handler;
  });

  useEffect(() => {
    if (!socket || !room) return;
    return subscribeToRoom(socket, room, event, (...args: A) => handlerRef.current(...args));
  }, [socket, room, event]);
};

/**
 * Subscribes to the heartbeats of every monitor in the workspace the address names, through that
 * workspace's room. The room is joined on connect and again after a reconnect, and left when the
 * address moves to another workspace or the caller unmounts, so the socket is only ever in the room
 * of the workspace on screen.
 */
export const useWorkspaceHeartbeats = <A extends unknown[]>(handler: (...args: A) => void) => {
  const { pathname } = useLocation();
  // The address may spell the ID in upper case, the room is named by the lower-case one
  const workspaceId = workspaceIdFromPathname(pathname)?.toLowerCase();
  const room = workspaceId ? workspaceRoom(workspaceId) : null;
  useSocketRoom(room, room ? heartbeatEvent(room) : '', handler);
};
