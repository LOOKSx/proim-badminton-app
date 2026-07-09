import { Component, OnInit, signal } from '@angular/core';
import { CommonModule } from '@angular/common';
import { HttpClient } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import liff from '@line/liff';

interface Player {
  id: number;
  name: string;
  timeSlot: string;
  date: string;
  joinedAt: string;
  isGuest: boolean;
  guestBy: string;
  paid: boolean;
  pictureUrl: string;
}

interface BotSetting {
  groupId: string;
  dailyPollEnabled: boolean;
  dailyPollTimeEnabled: boolean;
  dailyPollTime: string;
  cancellationDeadlineEnabled: boolean;
  cancellationDeadline: string;
  rulesEnabled: boolean;
  rules: string;
  skipNextPoll: boolean;
}

interface PermanentMember {
  id: number;
  name: string;
  timeSlot: string;
  groupId: string;
}

interface GroupAdmin {
  id: number;
  name: string;
  groupId: string;
}

interface MonthlyStats {
  totalSessions: number;
  totalPlayers: number;
  topPlayers: { name: string; count: number }[];
  popularSlots: { timeSlot: string; count: number }[];
}

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [CommonModule, FormsModule],
  templateUrl: './app.html',
  styleUrl: './app.css'
})
export class App implements OnInit {
  private apiUrl = window.location.hostname === 'localhost' || window.location.hostname === '127.0.0.1'
    ? 'http://localhost:8080/api' 
    : '/api';
  
  timeSlots = ['19:00-19:30', '19:30-20:00', '20:00-20:30', '20:30-21:00', '21:00+'];
  
  activeTab = signal<'booking' | 'settings'>('booking');
  players = signal<Player[]>([]);
  displayName = signal<string>('');
  isLoggedIn = signal<boolean>(false);
  activeGroupId = signal<string>('default_group');
  availableGroups = signal<string[]>([]);
  loginNameInput = '';
  
  // LINE Profile Info
  lineProfile = signal<{ displayName: string; pictureUrl: string; userId: string } | null>(null);
  
  // Settings Form
  settings = signal<BotSetting>({
    groupId: 'default_group',
    dailyPollEnabled: true,
    dailyPollTimeEnabled: true,
    dailyPollTime: '16:00',
    cancellationDeadlineEnabled: true,
    cancellationDeadline: '17:00',
    rulesEnabled: true,
    rules: '',
    skipNextPoll: false
  });
  
  // Permanent Members Form
  permanentMembers = signal<PermanentMember[]>([]);
  newPermName = '';
  newPermSlot = '19:00-19:30';

  // Admin Management Form
  admins = signal<GroupAdmin[]>([]);
  newAdminName = '';
  
  // Monthly Stats
  monthlyStats = signal<MonthlyStats | null>(null);

  // Date formatting
  thaiDate = signal<string>('');

  constructor(private http: HttpClient) {}

  ngOnInit() {
    this.setupDate();
    this.detectGroupId();
    this.initLiff();
  }

  detectGroupId() {
    let params = new URLSearchParams(window.location.search);
    let gId = params.get('groupId');
    if (!gId) {
      const hash = window.location.hash;
      if (hash.includes('groupId=')) {
        const match = hash.match(/groupId=([^&]+)/);
        if (match) gId = match[1];
      }
    }
    if (gId) {
      this.activeGroupId.set(gId);
      this.settings.update(s => ({ ...s, groupId: gId }));
    }
  }

  setupDate() {
    const today = new Date();
    const options: Intl.DateTimeFormatOptions = { 
      weekday: 'long', 
      year: '2-digit', 
      month: 'short', 
      day: 'numeric' 
    };
    const formatter = new Intl.DateTimeFormat('th-TH', options);
    this.thaiDate.set('🏸 แบดมินตัน ' + formatter.format(today));
  }

  initLiff() {
    // ⚡ เริ่มต้นระบบ LINE LIFF (ดึงชื่อรูปไลน์ออโต้เมื่อเปิดลิงก์ผ่านไลน์)
    liff.init({ liffId: "2006323608-J8n6x12e" }) 
      .then(() => {
        if (liff.isLoggedIn()) {
          liff.getProfile().then(profile => {
            this.lineProfile.set({
              displayName: profile.displayName,
              pictureUrl: profile.pictureUrl || '',
              userId: profile.userId
            });
            this.displayName.set(profile.displayName);
            this.isLoggedIn.set(true);
            this.loadAllData();
          });
        } else {
          // หากอยู่ใน LINE App ให้ล็อกอินอัตโนมัติ
          if (liff.isInClient()) {
            liff.login();
          } else {
            this.checkLocalLogin();
          }
        }
      })
      .catch((err) => {
        console.warn('Running outside LINE LIFF Environment:', err);
        this.checkLocalLogin();
      });
  }

  checkLocalLogin() {
    const savedName = localStorage.getItem('displayName');
    if (savedName) {
      this.displayName.set(savedName);
      this.isLoggedIn.set(true);
      this.loadAllData();
    }
  }

  login() {
    if (this.loginNameInput.trim()) {
      const name = this.loginNameInput.trim();
      localStorage.setItem('displayName', name);
      this.displayName.set(name);
      this.isLoggedIn.set(true);
      this.loadAllData();
    }
  }

  logout() {
    localStorage.removeItem('displayName');
    this.isLoggedIn.set(false);
    this.displayName.set('');
    this.players.set([]);
    this.lineProfile.set(null);
  }

  loadAllData() {
    this.loadSessions();
    this.loadSettings();
    this.loadPermanentMembers();
    this.loadAdmins();
    this.loadMonthlyStats();
    this.loadGroups();
  }

  loadSessions() {
    this.http.get<Player[]>(`${this.apiUrl}/sessions/today?groupId=${this.activeGroupId()}`).subscribe({
      next: (data) => this.players.set(data),
      error: (err) => console.error('Failed to load sessions', err)
    });
  }

  loadSettings() {
    this.http.get<BotSetting>(`${this.apiUrl}/settings?groupId=${this.activeGroupId()}`).subscribe({
      next: (data) => this.settings.set(data),
      error: (err) => console.error('Failed to load settings', err)
    });
  }

  saveSettings() {
    this.http.post<BotSetting>(`${this.apiUrl}/settings`, this.settings()).subscribe({
      next: (data) => {
        this.settings.set(data);
        alert('บันทึกการตั้งค่าระบบเรียบร้อยครับ! 🎉');
      },
      error: (err) => console.error('Failed to save settings', err)
    });
  }

  loadPermanentMembers() {
    this.http.get<PermanentMember[]>(`${this.apiUrl}/members/permanent?groupId=${this.activeGroupId()}`).subscribe({
      next: (data) => this.permanentMembers.set(data),
      error: (err) => console.error('Failed to load permanent members', err)
    });
  }

  addPermanentMember() {
    if (this.newPermName.trim()) {
      this.http.post<PermanentMember>(`${this.apiUrl}/members/permanent`, {
        name: this.newPermName.trim(),
        timeSlot: this.newPermSlot,
        groupId: this.activeGroupId()
      }).subscribe({
        next: () => {
          this.newPermName = '';
          this.loadPermanentMembers();
        },
        error: (err) => console.error('Failed to add permanent member', err)
      });
    }
  }

  deletePermanentMember(id: number) {
    this.http.delete(`${this.apiUrl}/members/permanent/${id}`).subscribe({
      next: () => this.loadPermanentMembers(),
      error: (err) => console.error('Failed to delete permanent member', err)
    });
  }

  // Admins Methods
  loadAdmins() {
    this.http.get<GroupAdmin[]>(`${this.apiUrl}/admins?groupId=${this.activeGroupId()}`).subscribe({
      next: (data) => this.admins.set(data),
      error: (err) => console.error('Failed to load admins', err)
    });
  }

  addAdmin() {
    if (this.newAdminName.trim()) {
      this.http.post<GroupAdmin>(`${this.apiUrl}/admins`, {
        name: this.newAdminName.trim(),
        groupId: this.activeGroupId()
      }).subscribe({
        next: () => {
          this.newAdminName = '';
          this.loadAdmins();
        },
        error: (err) => console.error('Failed to add admin', err)
      });
    }
  }

  deleteAdmin(id: number) {
    this.http.delete(`${this.apiUrl}/admins/${id}`).subscribe({
      next: () => this.loadAdmins(),
      error: (err) => console.error('Failed to delete admin', err)
    });
  }

  isAdmin(): boolean {
    if (this.admins().length === 0) {
      return true;
    }
    return this.admins().some(a => a.name.toLowerCase() === this.displayName().toLowerCase());
  }

  loadMonthlyStats() {
    this.http.get<MonthlyStats>(`${this.apiUrl}/stats/monthly?groupId=${this.activeGroupId()}`).subscribe({
      next: (data) => this.monthlyStats.set(data),
      error: (err) => console.error('Failed to load stats', err)
    });
  }

  joinSlot(timeSlot: string) {
    // ⚡ ส่งรูปโพรไฟล์จาก LINE ไปเก็บเข้าฐานข้อมูลด้วยเมื่อมีคนกดจองผ่านเว็บ/มือถือ
    this.http.post<Player>(`${this.apiUrl}/sessions/join`, {
      name: this.displayName(),
      timeSlot: timeSlot,
      pictureUrl: this.lineProfile()?.pictureUrl || '',
      groupId: this.activeGroupId()
    }).subscribe({
      next: () => this.loadSessions(),
      error: (err) => console.error('Failed to join', err)
    });
  }

  cancelJoin() {
    this.http.post(`${this.apiUrl}/sessions/cancel`, {
      name: this.displayName(),
      groupId: this.activeGroupId()
    }).subscribe({
      next: () => this.loadSessions(),
      error: (err) => console.error('Failed to cancel', err)
    });
  }

  switchTab(tab: 'booking' | 'settings') {
    this.activeTab.set(tab);
    if (tab === 'settings') {
      this.loadAllData();
    }
  }

  getPlayersInSlot(slot: string): Player[] {
    return this.players().filter(p => p.timeSlot === slot);
  }

  getTotalPlayers(): number {
    return this.players().length;
  }

  isJoinedSlot(slot: string): boolean {
    const myPlayer = this.players().find(p => p.name === this.displayName());
    return myPlayer ? myPlayer.timeSlot === slot : false;
  }

  hasJoined(): boolean {
    return this.players().some(p => p.name === this.displayName());
  }

  loadGroups() {
    this.http.get<string[]>(`${this.apiUrl}/groups`).subscribe({
      next: (data) => {
        const list = data || [];
        if (list.indexOf(this.activeGroupId()) === -1) {
          list.push(this.activeGroupId());
        }
        this.availableGroups.set(list);
      },
      error: (err) => console.error('Failed to load groups', err)
    });
  }

  onGroupChange(newGroupId: string) {
    this.activeGroupId.set(newGroupId);
    this.settings.update(s => ({ ...s, groupId: newGroupId }));
    this.loadAllData();
  }
}
