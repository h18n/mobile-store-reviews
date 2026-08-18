import { Navigate, Route, Routes } from 'react-router-dom';
import NavRail from './components/NavRail';
import Inbox from './screens/Inbox';

export default function App() {
  return (
    <div style={{ display: 'flex', height: '100vh', width: '100%', overflow: 'hidden' }}>
      <NavRail />
      <div style={{ flex: 1, display: 'flex', flexDirection: 'column', minWidth: 0 }}>
        <Routes>
          <Route path="/" element={<Navigate to="/inbox" replace />} />
          <Route path="/inbox" element={<Inbox />} />
          {/* Remaining screens are added in Tasks 15-18. */}
          <Route path="*" element={<Navigate to="/inbox" replace />} />
        </Routes>
      </div>
    </div>
  );
}
