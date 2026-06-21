import { MantineProvider } from '@mantine/core';
import '@mantine/core/styles.css';
import { cleanup, render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router-dom';
import { afterEach, describe, expect, it } from 'vitest';

import { appRoutes } from '../../src/app/routes';

afterEach(() => {
  cleanup();
});

function renderShell(initialEntry = '/users') {
  const router = createMemoryRouter(appRoutes, { initialEntries: [initialEntry] });
  return render(
    <MantineProvider>
      <RouterProvider router={router} />
    </MantineProvider>,
  );
}

function getNavbar() {
  return screen.getByRole('navigation');
}

function getMain() {
  return screen.getByRole('main');
}

describe('AppShell', () => {
  it('renders header with breadcrumb and operator-identity region', () => {
    renderShell('/users');

    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Users');
    expect(screen.getByTestId('operator-identity')).toBeInTheDocument();
  });

  it('renders navbar with three NavLinks', () => {
    renderShell('/users');
    const navbar = getNavbar();

    expect(within(navbar).getByRole('link', { name: 'Users' })).toBeInTheDocument();
    expect(within(navbar).getByRole('link', { name: 'Sessions' })).toBeInTheDocument();
    expect(within(navbar).getByRole('link', { name: 'Audit' })).toBeInTheDocument();
  });

  it('navigates between routes within the persistent shell', async () => {
    const user = userEvent.setup();
    renderShell('/users');
    const navbar = getNavbar();

    expect(within(getMain()).getByText('Users')).toBeInTheDocument();
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Users');
    expect(screen.getByTestId('operator-identity')).toBeInTheDocument();

    await user.click(within(navbar).getByRole('link', { name: 'Sessions' }));
    expect(within(getMain()).getByText('Sessions')).toBeInTheDocument();
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Sessions');
    expect(screen.getByTestId('operator-identity')).toBeInTheDocument();

    await user.click(within(navbar).getByRole('link', { name: 'Audit' }));
    expect(within(getMain()).getByText('Audit')).toBeInTheDocument();
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Audit');
    expect(screen.getByTestId('operator-identity')).toBeInTheDocument();

    await user.click(within(navbar).getByRole('link', { name: 'Users' }));
    expect(within(getMain()).getByText('Users')).toBeInTheDocument();
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Users');
  });

  it('marks the active NavLink and updates breadcrumb on navigation', async () => {
    const user = userEvent.setup();
    renderShell('/users');
    const navbar = getNavbar();

    const usersLink = within(navbar).getByRole('link', { name: 'Users' });
    const sessionsLink = within(navbar).getByRole('link', { name: 'Sessions' });
    const auditLink = within(navbar).getByRole('link', { name: 'Audit' });

    expect(usersLink).toHaveAttribute('data-active', 'true');
    expect(sessionsLink).not.toHaveAttribute('data-active', 'true');
    expect(auditLink).not.toHaveAttribute('data-active', 'true');
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Users');

    await user.click(sessionsLink);
    expect(sessionsLink).toHaveAttribute('data-active', 'true');
    expect(usersLink).not.toHaveAttribute('data-active', 'true');
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Sessions');

    await user.click(auditLink);
    expect(auditLink).toHaveAttribute('data-active', 'true');
    expect(sessionsLink).not.toHaveAttribute('data-active', 'true');
    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Audit');
  });

  it('redirects / to /users', () => {
    renderShell('/');

    expect(screen.getByTestId('breadcrumb')).toHaveTextContent('Users');
    expect(within(getMain()).getByText('Users')).toBeInTheDocument();
  });
});
