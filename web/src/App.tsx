import { Navigate, Route, Routes } from 'react-router-dom';
import NavRail from './components/NavRail';

export default function App() {
  return (
    <div style={{ display: 'flex', height: '100vh', width: '100%', overflow: 'hidden' }}>
      <NavRail />
      <div style={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        <Routes>
          <Route path="/" element={<Navigate to="/inbox" replace />} />
          {/* Screens are added in Tasks 12-18. */}
          <Route path="*" element={<Navigate to="/inbox" replace />} />
        </Routes>
      </div>
    </div>
  );
}
