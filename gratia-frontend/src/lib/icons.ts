/** Inline SVG paths (Lucide-compatible strokes) for Icon.astro */
export const iconPaths: Record<string, { d: string; fill?: boolean }> = {
  layoutDashboard: {
    d: 'M3 3h7v9H3zM14 3h7v5h-7zM14 12h7v9h-7zM3 16h7v5H3z',
    fill: false,
  },
  messageSquare: {
    d: 'M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z',
    fill: false,
  },
  bot: {
    d: 'M12 8V4H8M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM12 8h4M8 8H4M9 16v2M15 16v2M8 20h8',
    fill: false,
  },
  bookOpen: {
    d: 'M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2zM22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z',
    fill: false,
  },
  database: {
    d: 'M12 2v20M4.93 4.93a10 10 0 0 0 0 14.14M19.07 4.93a10 10 0 0 1 0 14.14M2 12h4M18 12h4',
    fill: false,
  },
  zap: {
    d: 'M13 2 3 14h9l-1 8 10-12h-9l1-8z',
    fill: false,
  },
  users: {
    d: 'M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2M9 7a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM22 21v-2a4 4 0 0 0-3-3.87M16 3.13a4 4 0 0 1 0 7.75',
    fill: false,
  },
  settings: {
    d: 'M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z',
    fill: false,
  },
  shieldAlert: {
    d: 'M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10zM12 8v4M12 16h.01',
    fill: false,
  },
  listTodo: {
    d: 'M13 5h8M13 9h5M13 15h8M13 19h5M3 5a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5zM3 13a2 2 0 0 1 2-2h2a2 2 0 0 1 2 2v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-6z',
    fill: false,
  },
  barChart: {
    d: 'M3 3v18h18M7 16V9M12 16V5M17 16v-3',
    fill: false,
  },
  fileCode: {
    d: 'M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8zM14 2v6h6M10 13l-2 2 2 2M14 17l2-2-2-2',
    fill: false,
  },
  logOut: {
    d: 'M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4M16 17l5-5-5-5M21 12H9',
    fill: false,
  },
  menu: {
    d: 'M4 6h16M4 12h16M4 18h16',
    fill: false,
  },
  chevronDown: {
    d: 'M6 9l6 6 6-6',
    fill: false,
  },
  sun: {
    d: 'M12 3v2M12 19v2M4.22 4.22l1.42 1.42M18.36 18.36l1.42 1.42M3 12h2M19 12h2M4.22 19.78l1.42-1.42M18.36 5.64l1.42-1.42M12 7a5 5 0 1 0 0 10 5 5 0 0 0 0-10z',
    fill: false,
  },
  moon: {
    d: 'M21 12.79A9 9 0 1 1 11.21 3 7 7 0 0 0 21 12.79z',
    fill: false,
  },
  plus: {
    d: 'M12 5v14M5 12h14',
    fill: false,
  },
  upload: {
    d: 'M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4M17 8l-5-5-5 5M12 3v12',
    fill: false,
  },
  x: {
    d: 'M18 6 6 18M6 6l12 12',
    fill: false,
  },
};
