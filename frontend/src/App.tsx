import { FormEvent, useCallback, useEffect, useState } from 'react'
import { api, login, setToken, type Booking, type ClosedDay, type FitnessClass, type Schedule, type User } from './api'

const weekdays = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday', 'Sunday']
const formatDate = (value: string) => new Intl.DateTimeFormat(undefined, { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }).format(new Date(value))

function Login({ onLogin }: { onLogin: () => void }) {
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  async function submit(event: FormEvent) {
    event.preventDefault(); setBusy(true); setError('')
    try { await login(username, password); onLogin() }
    catch (e) { setError((e as Error).message) }
    finally { setBusy(false) }
  }
  return <main className="login-shell"><div className="login-card"><div className="brand">FIT<span>DESK</span><span className="brand-dot">.</span></div>
    <p className="eyebrow">YOUR STUDIO, YOUR SPACE</p><h1>Good to see you.</h1><p className="muted">Sign in to manage your classes and make time for movement.</p>
    <form onSubmit={submit}><label>Username<input required autoComplete="username" value={username} onChange={e => setUsername(e.target.value)} /></label>
      <label>Password<input required type="password" autoComplete="current-password" value={password} onChange={e => setPassword(e.target.value)} /></label>
      {error && <p role="alert" className="message error">{error}</p>}<button className="primary full" disabled={busy}>{busy ? 'Signing in…' : 'Sign in →'}</button></form>
    <p className="hint">Ask your studio administrator for an account.</p></div></main>
}

function Dashboard({ user, onLogout }: { user: User; onLogout: () => void }) {
  const [classes, setClasses] = useState<FitnessClass[]>([])
  const [bookings, setBookings] = useState<Booking[]>([])
  const [trainers, setTrainers] = useState<User[]>([])
  const [schedules, setSchedules] = useState<Schedule[]>([])
  const [closedDays, setClosedDays] = useState<ClosedDay[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [tab, setTab] = useState<'classes' | 'schedule' | 'closed'>('classes')
  const [title, setTitle] = useState('')
  const [trainer, setTrainer] = useState('')
  const [startsAt, setStartsAt] = useState('')
  const [endsAt, setEndsAt] = useState('')
  const [capacity, setCapacity] = useState(12)
  const [weekday, setWeekday] = useState(0)
  const [startTime, setStartTime] = useState('09:00')
  const [endTime, setEndTime] = useState('17:00')
  const [scheduleTrainer, setScheduleTrainer] = useState('')
  const [closedDate, setClosedDate] = useState('')
  const [reason, setReason] = useState('')
  const [reassignId, setReassignId] = useState<number | null>(null)
  const [replacement, setReplacement] = useState('')

  const load = useCallback(async () => {
    setLoading(true); setError('')
    try {
      const [c, t, s, d, b] = await Promise.all([
        api<FitnessClass[]>('/classes/'), api<User[]>('/trainers/'), api<Schedule[]>('/schedules/'),
        api<ClosedDay[]>('/closed-days/'), user.role === 'member' ? api<Booking[]>('/bookings/') : Promise.resolve([]),
      ])
      setClasses(c); setTrainers(t); setSchedules(s); setClosedDays(d); setBookings(b)
    } catch (e) { setError((e as Error).message) }
    finally { setLoading(false) }
  }, [user.role])
  useEffect(() => { void load() }, [load])

  async function act(action: () => Promise<unknown>, success: string) {
    setBusy(true); setError(''); setNotice('')
    try { await action(); setNotice(success); await load(); return true }
    catch (e) { setError((e as Error).message); return false }
    finally { setBusy(false) }
  }
  const upcoming = classes.filter(c => !c.cancelled && new Date(c.starts_at) > new Date())
  const myBookings = bookings.filter(b => !b.cancelled)
  const displayName = user.first_name || user.username

  return <div className="app-shell"><aside className="sidebar"><div className="brand">FIT<span>DESK</span><span className="brand-dot">.</span></div>
    <p className="sidebar-label">WORKSPACE</p><nav aria-label="Main navigation"><button className={tab === 'classes' ? 'nav active' : 'nav'} onClick={() => setTab('classes')}>◫ <span>Classes</span></button>
      {user.role !== 'member' && <button className={tab === 'schedule' ? 'nav active' : 'nav'} onClick={() => setTab('schedule')}>◷ <span>Trainer schedule</span></button>}
      {user.role === 'admin' && <button className={tab === 'closed' ? 'nav active' : 'nav'} onClick={() => setTab('closed')}>▦ <span>Closed days</span></button>}</nav>
    <div className="sidebar-bottom"><div className="avatar">{displayName.charAt(0).toUpperCase()}</div><div><strong>{displayName}</strong><small>{user.role}</small></div><button className="logout" aria-label="Sign out" title="Sign out" onClick={onLogout}>↗</button></div>
  </aside><main className="main"><header className="topbar"><span>FITDESK / {tab.toUpperCase()}</span><span className="role-tag">{user.role} space</span></header>
    <div className="content"><div className="page-heading"><div><p className="eyebrow">MOVE WITH PURPOSE</p><h1>{tab === 'classes' ? `Welcome back, ${displayName}.` : tab === 'schedule' ? 'Trainer schedule' : 'Studio closed days'}</h1>
      <p className="muted">{tab === 'classes' ? user.role === 'member' ? 'Find your next class and make it yours.' : 'Your studio at a glance.' : tab === 'schedule' ? 'Set the weekly hours when trainers are available.' : 'Keep your studio calendar up to date.'}</p></div>
      <button className="outline refresh" onClick={() => void load()} disabled={loading}>↻ Refresh</button></div>
    {error && <div className="message error" role="alert">{error} <button onClick={() => void load()}>Retry</button></div>}
    {notice && <p className="message success" role="status">{notice}</p>}
    {loading ? <p className="loading" role="status">Loading your studio…</p> : <>
      {tab === 'classes' && <>
        <div className="metrics"><div><span>UPCOMING CLASSES</span><strong>{upcoming.length}</strong></div><div><span>{user.role === 'member' ? 'MY BOOKINGS' : 'ACTIVE TRAINERS'}</span><strong>{user.role === 'member' ? myBookings.length : trainers.length}</strong></div><div><span>STUDIO STATUS</span><strong className="status-open">● Open</strong></div></div>
        {user.role === 'admin' && <section className="panel"><div className="section-heading"><div><p className="eyebrow">BUILD YOUR TIMETABLE</p><h2>Create a class</h2></div></div>
          <form className="form-grid" onSubmit={e => { e.preventDefault(); void act(() => api('/classes/', { method: 'POST', body: JSON.stringify({ title, trainer: Number(trainer), starts_at: new Date(startsAt).toISOString(), ends_at: new Date(endsAt).toISOString(), capacity }) }), 'Class created.') }}>
            <label>Class name<input required placeholder="e.g. Morning Flow" value={title} onChange={e => setTitle(e.target.value)} /></label><label>Trainer<select required value={trainer} onChange={e => setTrainer(e.target.value)}><option value="">Choose a trainer</option>{trainers.map(t => <option key={t.id} value={t.id}>{t.first_name || t.username} {t.last_name}</option>)}</select></label>
            <label>Starts<input type="datetime-local" required value={startsAt} onChange={e => setStartsAt(e.target.value)} /></label><label>Ends<input type="datetime-local" required value={endsAt} onChange={e => setEndsAt(e.target.value)} /></label>
            <label>Capacity<input type="number" min="1" required value={capacity} onChange={e => setCapacity(Number(e.target.value))} /></label><button className="primary form-button" disabled={busy}>Create class →</button></form></section>}
        {user.role === 'member' && myBookings.length > 0 && <section className="panel"><div className="section-heading"><div><p className="eyebrow">YOUR COMMITMENTS</p><h2>My bookings</h2></div></div><div className="booking-list">{myBookings.map(b => <div key={b.id} className="booking-row"><span>{b.fitness_class.title}{b.fitness_class.cancelled ? ' (class cancelled)' : ''} <small>· {formatDate(b.fitness_class.starts_at)}</small></span><button className="text-button" disabled={busy} onClick={() => void act(() => api(`/bookings/${b.id}/cancel/`, { method: 'POST' }), 'Booking cancelled.')}>Cancel booking</button></div>)}</div></section>}
        <section className="panel"><div className="section-heading"><div><p className="eyebrow">FIND YOUR FLOW</p><h2>Upcoming classes</h2></div><span className="count">{upcoming.length} classes</span></div>
          {upcoming.length === 0 ? <p className="empty">No upcoming classes yet. {user.role === 'admin' ? 'Create one above to get started.' : 'Check back soon for new sessions.'}</p> : <div className="class-grid">{upcoming.map(c => <article className="class-card" key={c.id}><div className="card-top"><span className="pill">GROUP CLASS</span><span className="spots">{c.capacity - c.booked_count} spots left</span></div><h3>{c.title}</h3><p className="class-date">{formatDate(c.starts_at)} – {new Intl.DateTimeFormat(undefined, { hour: 'numeric', minute: '2-digit' }).format(new Date(c.ends_at))}</p><p className="class-trainer">↗ &nbsp;{c.trainer_name || trainers.find(t => t.id === c.trainer)?.username}</p><div className="card-bottom"><span>{c.booked_count} / {c.capacity} booked</span>
            {user.role === 'member' && <button className="primary small" disabled={busy || c.is_booked || c.booked_count >= c.capacity} onClick={() => void act(() => api(`/classes/${c.id}/book/`, { method: 'POST' }), 'You are booked in!')}>{c.is_booked ? 'Booked ✓' : c.booked_count >= c.capacity ? 'Full' : 'Book spot →'}</button>}
            {user.role === 'admin' && <div className="card-actions"><button className="text-button" disabled={busy} onClick={() => { setReassignId(reassignId === c.id ? null : c.id); setReplacement('') }}>Reassign</button><button className="text-button danger" disabled={busy} onClick={() => { if (window.confirm(`Cancel ${c.title}? Booked members will be notified.`)) void act(() => api(`/classes/${c.id}/cancel/`, { method: 'POST' }), 'Class cancelled and members notified.') }}>Cancel</button></div>}</div>
            {reassignId === c.id && user.role === 'admin' && <form className="reassign" onSubmit={async e => { e.preventDefault(); const saved = await act(() => api(`/classes/${c.id}/reassign/`, { method: 'POST', body: JSON.stringify({ trainer: Number(replacement) }) }), 'Class reassigned and members notified.'); if (saved) setReassignId(null) }}><label>New trainer<select required value={replacement} onChange={e => setReplacement(e.target.value)}><option value="">Select trainer</option>{trainers.filter(t => t.id !== c.trainer).map(t => <option key={t.id} value={t.id}>{t.first_name || t.username} {t.last_name}</option>)}</select></label><button className="primary small" disabled={busy}>Save</button></form>}
          </article>)}</div>}</section></>}
      {tab === 'schedule' && user.role !== 'member' && <><section className="panel"><div className="section-heading"><div><p className="eyebrow">WEEKLY AVAILABILITY</p><h2>Add working hours</h2></div></div><form className="form-grid" onSubmit={e => { e.preventDefault(); void act(() => api('/schedules/', { method: 'POST', body: JSON.stringify({ trainer: user.role === 'trainer' ? user.id : Number(scheduleTrainer), weekday, start_time: startTime, end_time: endTime }) }), 'Working hours saved.') }}>
        {user.role === 'admin' && <label>Trainer<select required value={scheduleTrainer} onChange={e => setScheduleTrainer(e.target.value)}><option value="">Choose a trainer</option>{trainers.map(t => <option key={t.id} value={t.id}>{t.first_name || t.username} {t.last_name}</option>)}</select></label>}
        <label>Day<select value={weekday} onChange={e => setWeekday(Number(e.target.value))}>{weekdays.map((day, index) => <option key={day} value={index}>{day}</option>)}</select></label><label>From<input type="time" required value={startTime} onChange={e => setStartTime(e.target.value)} /></label><label>Until<input type="time" required value={endTime} onChange={e => setEndTime(e.target.value)} /></label><button className="primary form-button" disabled={busy}>Add hours →</button></form></section>
        <section className="panel"><div className="section-heading"><h2>Weekly hours</h2></div>{schedules.length ? <div className="booking-list">{schedules.map(s => <div key={s.id} className="booking-row"><span><strong>{weekdays[s.weekday]}</strong> · {s.start_time.slice(0, 5)} – {s.end_time.slice(0, 5)} <small>· {trainers.find(t => t.id === s.trainer)?.first_name || trainers.find(t => t.id === s.trainer)?.username}</small></span><button className="text-button danger" disabled={busy} onClick={() => void act(() => api(`/schedules/${s.id}/`, { method: 'DELETE' }), 'Working hours removed.')}>Remove</button></div>)}</div> : <p className="empty">No working hours yet. Add a schedule above.</p>}</section></>}
      {tab === 'closed' && user.role === 'admin' && <><section className="panel"><div className="section-heading"><div><p className="eyebrow">STUDIO CALENDAR</p><h2>Mark a closed day</h2></div></div><form className="form-grid" onSubmit={e => { e.preventDefault(); void act(() => api('/closed-days/', { method: 'POST', body: JSON.stringify({ date: closedDate, reason }) }), 'Closed day added.') }}><label>Date<input required type="date" value={closedDate} onChange={e => setClosedDate(e.target.value)} /></label><label>Reason<input value={reason} onChange={e => setReason(e.target.value)} placeholder="e.g. Public holiday" /></label><button className="primary form-button" disabled={busy}>Close studio →</button></form></section>
        <section className="panel"><div className="section-heading"><h2>Closed dates</h2></div>{closedDays.length ? <div className="booking-list">{closedDays.map(d => <div key={d.id} className="booking-row"><span>{d.date} <small>· {d.reason || 'Studio closed'}</small></span><button className="text-button danger" disabled={busy} onClick={() => void act(() => api(`/closed-days/${d.id}/`, { method: 'DELETE' }), 'Closed day removed.')}>Remove</button></div>)}</div> : <p className="empty">No closed days. Your studio is open as scheduled.</p>}</section></>}
    </>}</div></main></div>
}

export default function App() {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const identify = useCallback(async () => {
    setLoading(true)
    try { setUser(await api<User>('/me/')); setError('') }
    catch { setToken(null); setUser(null); setError('Could not load your account. Please sign in again.') }
    finally { setLoading(false) }
  }, [])
  useEffect(() => { if (sessionStorage.getItem('fitdesk_access')) void identify(); else setLoading(false) }, [identify])
  if (loading) return <main className="login-shell"><p role="status">Loading FitDesk…</p></main>
  if (!user) return <>{error && <p className="message error" role="alert">{error}</p>}<Login onLogin={() => void identify()} /></>
  return <Dashboard user={user} onLogout={() => { setToken(null); setUser(null) }} />
}
