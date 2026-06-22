import { MantineProvider, createTheme } from '@mantine/core';
import { Notifications } from '@mantine/notifications';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { RouterProvider } from 'react-router-dom';
import { SWRConfig } from 'swr';

import { router } from './app/routes';
import './index.css';

const theme = createTheme({});

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <MantineProvider theme={theme}>
      <SWRConfig value={{ revalidateOnFocus: true, revalidateOnReconnect: true }}>
        <Notifications position="top-right" />
        <RouterProvider router={router} />
      </SWRConfig>
    </MantineProvider>
  </StrictMode>,
);
