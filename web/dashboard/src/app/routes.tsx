/* eslint-disable react-refresh/only-export-components -- routes file intentionally mixes component definitions with non-component exports (appRoutes for test isolation, router for main.tsx) */
import { createBrowserRouter, Navigate, type RouteObject } from 'react-router-dom';

import AuditRoute from '../routes/AuditRoute';
import SessionsRoute from '../routes/SessionsRoute';
import UsersRoute from '../routes/UsersRoute';
import { ClientDetailRoute } from '../features/users/ClientDetailRoute';
import { AppShell } from './AppShell';

function NotFoundRoute() {
  return <div>Page not found</div>;
}

export const appRoutes: RouteObject[] = [
  {
    path: '/',
    element: <AppShell />,
    children: [
      { index: true, element: <Navigate to="/users" replace /> },
      { path: 'users', element: <UsersRoute /> },
      { path: 'users/:clientId', element: <ClientDetailRoute /> },
      { path: 'sessions', element: <SessionsRoute /> },
      { path: 'audit', element: <AuditRoute /> },
      { path: '*', element: <NotFoundRoute /> },
    ],
  },
];

export const router = createBrowserRouter(appRoutes);
