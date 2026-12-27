import { createRoot } from 'react-dom/client'

const page = location.pathname === '/' ? import('./Home') : import('./admin/Admin')
page.then(({ default: Page }) => createRoot(document.getElementById('root')!).render(<Page />))
