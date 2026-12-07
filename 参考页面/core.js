/* =========================================================
   速立印 core.js
   数据模型 / 工具 / 3D 文件解析 / 报价引擎 / 3D 预览渲染器
   ========================================================= */

/* ---------- 基础工具 ---------- */
const $ = (s, r) => (r || document).querySelector(s);
const $$ = (s, r) => Array.from((r || document).querySelectorAll(s));
const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const money = n => '¥' + Number(n || 0).toFixed(2);
const num = n => Number(n || 0).toLocaleString('zh-CN', {maximumFractionDigits: 2});
const pad = (n, l) => String(n).padStart(l || 2, '0');
const rand = (a, b) => a + Math.random() * (b - a);
const pick = a => a[Math.floor(Math.random() * a.length)];

function nowStr(d) {
  d = d || new Date();
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
function shortDate(d) { d = d || new Date(); return `${pad(d.getMonth()+1)}/${pad(d.getDate())}`; }
function uid(prefix) { return (prefix || 'SLY') + Date.now().toString().slice(-8) + Math.floor(Math.random()*90+10); }

function toast(msg, ok) {
  const r = $('#toastRoot');
  const el = document.createElement('div');
  el.className = 'toast';
  el.innerHTML = `<b>${ok === false ? '!' : '✓'}</b><span>${esc(msg)}</span>`;
  r.appendChild(el);
  setTimeout(() => { el.style.opacity = '0'; el.style.transform = 'translateX(20px)'; el.style.transition = '.25s'; setTimeout(() => el.remove(), 260); }, 2600);
}

function openModal(title, body, footer, wide) {
  const r = $('#modalRoot');
  r.innerHTML = `<div class="mask" onclick="if(event.target===this)closeModal()">
    <div class="modal ${wide ? 'wide' : ''}">
      <div class="modal-h"><h3>${esc(title)}</h3><button class="x-btn" onclick="closeModal()">×</button></div>
      <div class="modal-b">${body}</div>
      ${footer ? `<div class="modal-f">${footer}</div>` : ''}
    </div></div>`;
}
function closeModal() { $('#modalRoot').innerHTML = ''; }

function openDrawer(title, body, footer) {
  const r = $('#modalRoot');
  r.innerHTML = `<div class="drawer-mask" onclick="if(event.target===this)closeModal()">
    <div class="drawer">
      <div class="drawer-h"><h3>${esc(title)}</h3><button class="x-btn" onclick="closeModal()">×</button></div>
      <div class="drawer-b">${body}</div>
      ${footer ? `<div class="drawer-f">${footer}</div>` : ''}
    </div></div>`;
}

/* ---------- 平台配置（后台可改，联动客户端报价） ---------- */
const DB = {
  config: {
    priceFDM: 0.20,          // 元 / 克
    priceSLA: 0.40,          // 元 / 克
    startFee: 6.00,          // 单件起步价
    density: { 'PLA': 1.24, 'PLA+': 1.26, 'ABS': 1.04, 'PETG': 1.27, 'TPU': 1.20, '标准树脂': 1.10, '韧性树脂': 1.12, '耐高温树脂': 1.15, '透明树脂': 1.08 },
    materialFactor: { 'PLA': 1, 'PLA+': 1.15, 'ABS': 1.1, 'PETG': 1.25, 'TPU': 1.8, '标准树脂': 1, '韧性树脂': 1.35, '耐高温树脂': 1.6, '透明树脂': 1.3 },
    layerFactor: { 0.1: 1.25, 0.2: 1, 0.3: 0.9 },
    post: [
      { key: 'remove', name: '去支撑 / 清洗', price: 3, unit: '件' },
      { key: 'sand',   name: '精细打磨',     price: 8, unit: '件' },
      { key: 'paint',  name: '喷漆上色',     price: 15, unit: '件' },
      { key: 'polish', name: '镜面抛光',     price: 20, unit: '件' }
    ],
    rush: { '次日达': 0, '当天达': 12 },   // 加急费
    express: { 'pickup': 0, 'express': 8 },
    share: { shop: 0.15, platform: 0.12, factory: 0.73 },
    autoDispatch: true,
    maxFiles: 20, maxSizeMB: 100,
    formats: ['stl','stp','step','obj','matpart','3mf']
  },

  shops: [
    { id:'S01', name:'速立印 · 川大望江店', area:'武侯区', owner:'王建军', phone:'138****2210', addr:'武侯区一环路南一段 24 号', orders: 186, month: 4286, status:'营业中', code:'884213', since:'2026-03' },
    { id:'S02', name:'速立印 · 电子科大店', area:'成华区', owner:'刘敏',   phone:'139****7742', addr:'成华区建设北路二段 4 号', orders: 152, month: 3512, status:'营业中', code:'731906', since:'2026-04' },
    { id:'S03', name:'速立印 · 天府三街店', area:'高新区', owner:'陈志远', phone:'137****5088', addr:'高新区天府三街 69 号', orders: 143, month: 3960, status:'营业中', code:'526184', since:'2026-04' },
    { id:'S04', name:'速立印 · 西南交大店', area:'金牛区', owner:'赵丽',   phone:'136****3391', addr:'金牛区二环路北一段 111 号', orders: 98, month: 2140, status:'营业中', code:'409377', since:'2026-06' },
    { id:'S05', name:'速立印 · 锦江文创店', area:'锦江区', owner:'周涛',   phone:'135****8864', addr:'锦江区红星路三段 1 号', orders: 76, month: 1788, status:'休息中', code:'602841', since:'2026-07' },
    { id:'S06', name:'速立印 · 龙泉创客店', area:'龙泉驿区', owner:'何静', phone:'134****1175', addr:'龙泉驿区驿都中路 88 号', orders: 61, month: 1324, status:'营业中', code:'915530', since:'2026-08' }
  ],

  factories: [
    { id:'F01', name:'双流智造中心 A 厂', area:'双流区', fdm: 24, sla: 8,  idle: 68, today: 42, score: 4.9, status:'接单中', crafts:['FDM','SLA'] },
    { id:'F02', name:'高新西精密打印厂', area:'高新西区', fdm: 16, sla: 14, idle: 52, today: 37, score: 4.8, status:'接单中', crafts:['FDM','SLA'] },
    { id:'F03', name:'龙泉驿增材工厂',   area:'龙泉驿区', fdm: 32, sla: 4,  idle: 81, today: 26, score: 4.7, status:'接单中', crafts:['FDM'] },
    { id:'F04', name:'成华光固化中心',   area:'成华区', fdm: 6,  sla: 20, idle: 44, today: 31, score: 4.9, status:'接单中', crafts:['SLA'] },
    { id:'F05', name:'温江快速打样厂',   area:'温江区', fdm: 18, sla: 6,  idle: 90, today: 12, score: 4.6, status:'待机', crafts:['FDM','SLA'] }
  ],

  customers: [
    { id:'C01', name:'李同学',   type:'高校学生',   school:'四川大学',       channel:'川大望江店扫码', orders: 14, spend: 1862.40, last:'11-28 16:42', city:'成都', craft:'FDM' },
    { id:'C02', name:'深蓝硬件', type:'硬件创业公司', school:'天府三街某科技', channel:'小程序自然搜索', orders: 38, spend: 12480.00, last:'11-29 09:18', city:'成都', craft:'SLA' },
    { id:'C03', name:'张创客',   type:'个人创客',   school:'—',             channel:'电子科大店扫码', orders: 9,  spend: 976.80,  last:'11-27 20:11', city:'成都', craft:'FDM' },
    { id:'C04', name:'王工',     type:'硬件创业公司', school:'某机器人工作室', channel:'天府三街店扫码', orders: 22, spend: 6430.50, last:'11-29 10:05', city:'成都', craft:'FDM' },
    { id:'C05', name:'陈小满',   type:'高校学生',   school:'电子科技大学',   channel:'电子科大店扫码', orders: 6,  spend: 512.20,  last:'11-26 14:33', city:'成都', craft:'FDM' },
    { id:'C06', name:'锦江设计工作室', type:'设计服务商', school:'—',        channel:'锦江文创店扫码', orders: 17, spend: 4388.00, last:'11-28 11:20', city:'成都', craft:'SLA' },
    { id:'C07', name:'刘博士',   type:'高校学生',   school:'西南交通大学',   channel:'西南交大店扫码', orders: 11, spend: 2240.60, last:'11-25 09:47', city:'成都', craft:'SLA' },
    { id:'C08', name:'极客实验室', type:'个人创客', school:'—',             channel:'小程序自然搜索', orders: 4,  spend: 388.00,  last:'11-24 18:02', city:'成都', craft:'FDM' }
  ],

  orders: [],
  settlements: [
    { id:'JS2026112801', target:'川大望江店', type:'图文店分润', period:'11/22 - 11/28', amount: 1128.60, status:'已结算' },
    { id:'JS2026112802', target:'双流智造中心 A 厂', type:'工厂货款', period:'11/22 - 11/28', amount: 5496.20, status:'已结算' },
    { id:'JS2026112803', target:'电子科大店', type:'图文店分润', period:'11/22 - 11/28', amount: 924.30, status:'待结算' },
    { id:'JS2026112804', target:'高新西精密打印厂', type:'工厂货款', period:'11/22 - 11/28', amount: 4488.00, status:'待结算' },
    { id:'JS2026112701', target:'天府三街店', type:'图文店分润', period:'11/15 - 11/21', amount: 1042.80, status:'已结算' },
    { id:'JS2026112702', target:'成华光固化中心', type:'工厂货款', period:'11/15 - 11/21', amount: 3876.50, status:'已结算' }
  ]
};

/* 订单状态字典 */
const ST = {
  pending:   { name:'待派单', cls:'orange' },
  producing: { name:'生产中', cls:'blue'  },
  quality:   { name:'质检中', cls:'purple'},
  pickup:    { name:'待取件', cls:'cyan'  },
  shipping:  { name:'配送中', cls:'blue'  },
  done:      { name:'已完成', cls:'green' }
};
const STATUS_FLOW = ['pending','producing','quality','pickup','shipping','done'];

/* ---------- 生成模拟订单 ---------- */
(function seedOrders() {
  const models = ['支架_v3.stl','齿轮组件.stl','外壳样件.step','灯罩_v2.obj','夹具底座.3mf','连接器壳体.stp','手板模型.stl','卡扣件.stl','叶轮.stl','旋钮_v1.stl','传感器支架.stl','面板样件.obj'];
  const shops = DB.shops, cus = DB.customers, facs = DB.factories;
  const states = ['pending','producing','pickup','done','producing','shipping','producing','quality','done','done','done','done','pickup','done','pending','producing'];
  for (let i = 0; i < 16; i++) {
    const c = cus[i % cus.length], s = shops[i % shops.length];
    const craft = (i % 3 === 1) ? 'SLA' : 'FDM';
    const grams = +(rand(28, 320)).toFixed(1);
    const qty = 1 + (i % 3);
    const unitPrice = craft === 'FDM' ? DB.config.priceFDM : DB.config.priceSLA;
    const matFee = +(grams * qty * unitPrice).toFixed(2);
    const amount = +(matFee + DB.config.startFee + (i % 4 === 0 ? 12 : 0) + (i % 2 ? 8 : 0)).toFixed(2);
    const d = new Date(2026, 10, 29 - Math.floor(i / 3), 9 + (i % 9), (i * 7) % 60);
    const st = states[i];
    const f = st === 'pending' ? null : facs[i % facs.length];
    DB.orders.push({
      id: 'SLY2026112' + pad(9 - Math.floor(i / 6)) + pad(1001 + i),
      customer: c.name, customerId: c.id, customerType: c.type, phone: '138****' + pad(1000 + i * 37, 4),
      shopId: s.id, shopName: s.name, factoryId: f ? f.id : null, factoryName: f ? f.name : '',
      craft, material: craft === 'FDM' ? pick(['PLA 白色','PLA+ 黑色','PETG 灰色','ABS 白色']) : pick(['标准树脂 白色','韧性树脂 灰色','透明树脂']),
      files: [{ name: models[i % models.length], grams, tris: Math.floor(rand(8000, 86000)), volume: +(grams / 1.24).toFixed(1), dims: `${Math.round(rand(40,160))}×${Math.round(rand(40,120))}×${Math.round(rand(20,90))} mm` }],
      grams, qty, amount, matFee,
      fee: { material: matFee, start: DB.config.startFee, post: i % 4 === 0 ? 12 : 0, rush: 0, express: i % 2 ? 8 : 0 },
      delivery: i % 2 ? 'express' : 'pickup',
      address: i % 2 ? '成都市武侯区科华北路 65 号' : (s.name + '（到店自提）'),
      rush: i % 4 === 0 ? '当天达' : '次日达',
      status: st, createdAt: nowStr(d),
      eta: i % 4 === 0 ? '今日 18:00 前' : '次日 12:00 前',
      pickupCode: pad(100000 + i * 7919, 6),
      remark: i % 5 === 0 ? '请勿自行去除支撑，需保留装配公差' : ''
    });
  }
  DB.orders.sort((a, b) => b.createdAt.localeCompare(a.createdAt));
})();

/* ---------- 报价引擎 ---------- */
function quote(cfg, files, opt) {
  const unit = opt.craft === 'FDM' ? cfg.priceFDM : cfg.priceSLA;
  const dens = cfg.density[opt.material] || 1.24;
  const mf = cfg.materialFactor[opt.material] || 1;
  const lf = cfg.layerFactor[opt.layer] || 1;
  const fill = opt.fill / 100;
  const weightFactor = 0.25 + 0.75 * fill;   // 外壳 + 填充（切片经验值）

  let totalGrams = 0, totalTri = 0;
  const rows = files.map(f => {
    const g = +(f.grams * weightFactor * (dens / 1.24)).toFixed(2);
    totalGrams += g * opt.qty;
    totalTri += f.tris || 0;
    return { ...f, gramsAdj: g };
  });
  const materialFee = +(totalGrams * unit * mf * lf).toFixed(2);
  const startFee = +(cfg.startFee * files.length * opt.qty).toFixed(2);
  const postFee = +(opt.post.reduce((s, k) => {
    const p = cfg.post.find(x => x.key === k); return s + (p ? p.price : 0);
  }, 0) * files.length * opt.qty).toFixed(2);
  const rushFee = +(cfg.rush[opt.rush] || 0).toFixed(2);
  const expressFee = +(cfg.express[opt.delivery] || 0).toFixed(2);
  const total = +(materialFee + startFee + postFee + rushFee + expressFee).toFixed(2);
  return { unit, totalGrams: +totalGrams.toFixed(2), materialFee, startFee, postFee, rushFee, expressFee, total, rows, totalTri, mf, lf, weightFactor };
}

/* ---------- 3D 文件解析 ---------- */
function vec3Stats(tris) {
  let mn = [Infinity, Infinity, Infinity], mx = [-Infinity, -Infinity, -Infinity];
  let vol = 0;
  for (const t of tris) {
    const [a, b, c] = t;
    for (let k = 0; k < 3; k++) {
      for (const v of [a[k], b[k], c[k]]) { if (v < mn[k]) mn[k] = v; if (v > mx[k]) mx[k] = v; }
    }
    const cx = b[1]*c[2] - b[2]*c[1], cy = b[2]*c[0] - b[0]*c[2], cz = b[0]*c[1] - b[1]*c[0];
    vol += (a[0]*cx + a[1]*cy + a[2]*cz) / 6;
  }
  const dim = mx.map((v, i) => +(v - mn[i]).toFixed(2));
  const boxVol = dim[0] * dim[1] * dim[2];           // mm³
  let cm3 = Math.abs(vol) / 1000;                     // mm³ -> cm³
  if (!isFinite(cm3) || cm3 <= 0 || cm3 > boxVol / 1000 * 1.4 || cm3 < boxVol / 1000 * 0.002) {
    cm3 = boxVol / 1000 * 0.32;                       // 退化时按包围盒形状系数估算
  }
  return { dims: dim, volumeCm3: +cm3.toFixed(2), boxMm3: boxVol };
}

function parseSTL(buf) {
  const dv = new DataView(buf), len = buf.byteLength;
  if (len < 84) return null;
  let tris = [], mode = '';
  const n = dv.getUint32(80, true);
  if (84 + n * 50 === len || Math.abs(84 + n * 50 - len) <= 2) {
    mode = '二进制 STL';
    let off = 84;
    for (let i = 0; i < n && off + 50 <= len; i++) {
      const t = [];
      for (let k = 0; k < 3; k++) {
        const o = off + 12 + k * 12;
        t.push([dv.getFloat32(o, true), dv.getFloat32(o + 4, true), dv.getFloat32(o + 8, true)]);
      }
      tris.push(t); off += 50;
    }
  } else {
    mode = 'ASCII STL';
    const txt = new TextDecoder().decode(new Uint8Array(buf));
    const re = /vertex\s+([-\d.]+(?:[eE][-+]?\d+)?)\s+([-\d.]+(?:[eE][-+]?\d+)?)\s+([-\d.]+(?:[eE][-+]?\d+)?)/gi;
    let m, vs = [];
    while ((m = re.exec(txt))) {
      vs.push([+m[1], +m[2], +m[3]]);
      if (vs.length === 3) { tris.push(vs); vs = []; }
    }
  }
  if (!tris.length) return null;
  const s = vec3Stats(tris);
  return { tris, ...s, mode, triCount: tris.length, grams: +(s.volumeCm3 * 1.24).toFixed(2) };
}

function parseOBJ(txt) {
  const verts = [], tris = [];
  const lines = txt.split(/\r?\n/);
  for (const line of lines) {
    if (line.startsWith('v ')) {
      const p = line.trim().split(/\s+/); verts.push([+p[1], +p[2], +p[3]]);
    } else if (line.startsWith('f ')) {
      const p = line.trim().split(/\s+/).slice(1).map(x => parseInt(x.split('/')[0], 10));
      const idx = p.map(i => i < 0 ? verts.length + i : i - 1);
      for (let k = 1; k < idx.length - 1; k++) {
        const t = [verts[idx[0]], verts[idx[k]], verts[idx[k+1]]];
        if (t.every(v => v && v.every(Number.isFinite))) tris.push(t);
      }
    }
  }
  if (!verts.length) return null;
  if (tris.length) {
    const s = vec3Stats(tris);
    return { tris, ...s, mode: 'OBJ 网格', triCount: tris.length, grams: +(s.volumeCm3 * 1.24).toFixed(2) };
  }
  // 无面信息：点云 + 包围盒估算
  let mn=[Infinity,Infinity,Infinity], mx=[-Infinity,-Infinity,-Infinity];
  verts.forEach(v => v.forEach((x,k)=>{ if(x<mn[k])mn[k]=x; if(x>mx[k])mx[k]=x; }));
  const dim = mx.map((v,i)=>+(v-mn[i]).toFixed(2));
  const cm3 = dim[0]*dim[1]*dim[2]/1000*0.32;
  return { tris: [], points: verts, dims: dim, volumeCm3:+cm3.toFixed(2), mode:'OBJ 点云（估算）', triCount:0, grams: +(cm3*1.24).toFixed(2) };
}

function estimateOther(file, ext) {
  // STEP / STP / 3MF / MATPART：前端仅做体积预估，精确解析由工厂端切片引擎完成
  const mb = file.size / 1024 / 1024;
  const cm3 = Math.max(2, Math.min(900, mb * 26 + rand(6, 28)));
  return {
    tris: [], points: null, dims: [+(Math.cbrt(cm3*1000)).toFixed(1), +(Math.cbrt(cm3*1000)*0.72).toFixed(1), +(Math.cbrt(cm3*1000)*0.5).toFixed(1)],
    volumeCm3: +cm3.toFixed(2), mode: ext.toUpperCase() + ' 预估（工厂端复核）',
    triCount: 0, grams: +(cm3 * 1.24).toFixed(2)
  };
}

/* ---------- 内置示例模型（无需文件即可体验） ---------- */
function boxTris(cx, cy, cz, w, h, d) {
  const x0=cx-w/2,x1=cx+w/2,y0=cy-h/2,y1=cy+h/2,z0=cz-d/2,z1=cz+d/2;
  const v=[[x0,y0,z0],[x1,y0,z0],[x1,y1,z0],[x0,y1,z0],[x0,y0,z1],[x1,y0,z1],[x1,y1,z1],[x0,y1,z1]];
  const f=[[0,3,2],[0,2,1],[4,5,6],[4,6,7],[0,1,5],[0,5,4],[1,2,6],[1,6,5],[2,3,7],[2,7,6],[3,0,4],[3,4,7]];
  return f.map(q => q.map(i => v[i]));
}
function gearTris(teeth, rO, rI, h, rH) {
  const N = teeth * 4, pts = [], tris = [];
  for (let i = 0; i < N; i++) {
    const a = i / N * Math.PI * 2, r = (i % 4 === 1 || i % 4 === 2) ? rO : rI;
    pts.push([Math.cos(a)*r, Math.sin(a)*r]);
  }
  const T = [], B = [], Ti = [], Bi = [];
  pts.forEach(p => { T.push([p[0],p[1],h/2]); B.push([p[0],p[1],-h/2]); Ti.push([Math.cos(Math.atan2(p[1],p[0]))*rH, Math.sin(Math.atan2(p[1],p[0]))*rH, h/2]); Bi.push([Math.cos(Math.atan2(p[1],p[0]))*rH, Math.sin(Math.atan2(p[1],p[0]))*rH, -h/2]); });
  for (let i = 0; i < N; i++) {
    const j = (i+1)%N;
    tris.push([T[i],T[j],Ti[j]],[T[i],Ti[j],Ti[i]]);
    tris.push([B[j],B[i],Bi[i]],[B[j],Bi[i],Bi[j]]);
    tris.push([T[i],B[i],B[j]],[T[i],B[j],T[j]]);
    tris.push([Ti[j],Bi[j],Bi[i]],[Ti[j],Bi[i],Ti[i]]);
  }
  return tris;
}
function latheTris(profile, seg) {
  const tris = [];
  for (let i = 0; i < profile.length - 1; i++) {
    const [r0,z0] = profile[i], [r1,z1] = profile[i+1];
    for (let j = 0; j < seg; j++) {
      const a0 = j/seg*Math.PI*2, a1 = (j+1)/seg*Math.PI*2;
      const p = (r,z,a) => [Math.cos(a)*r, Math.sin(a)*r, z];
      tris.push([p(r0,z0,a0),p(r1,z1,a0),p(r1,z1,a1)]);
      tris.push([p(r0,z0,a0),p(r1,z1,a1),p(r0,z0,a1)]);
    }
  }
  return tris;
}
const SAMPLES = [
  { name:'齿轮组件_示例.stl', build: () => gearTris(16, 1, 0.80, 0.34, 0.26) },
  { name:'L型支架_示例.stl', build: () => [...boxTris(0,0,0,1.8,0.28,0.8), ...boxTris(-0.76,0.6,0,0.28,1.0,0.8)] },
  { name:'花瓶外壳_示例.stl', build: () => latheTris([[0.55,-1],[0.62,-0.6],[0.78,0],[0.66,0.55],[0.42,0.9],[0.48,1.05]], 30) },
  { name:'多孔面板_示例.stl', build: () => [...boxTris(0,0,0,1.9,1.3,0.14), ...boxTris(-0.55,0.32,0.1,0.3,0.3,0.12), ...boxTris(0.55,0.32,0.1,0.3,0.3,0.12), ...boxTris(-0.55,-0.32,0.1,0.3,0.3,0.12), ...boxTris(0.55,-0.32,0.1,0.3,0.3,0.12)] }
];
function sampleModel(i) {
  const s = SAMPLES[i % SAMPLES.length];
  const K = 32;  // 内置示例按真实毫米尺度生成，使克重与报价具备可比性
  const tris = s.build().map(t => t.map(v => v.map(x => x * K)));
  const st = vec3Stats(tris);
  return { name: s.name, size: 1024 * 240, ext: 'stl', ...st, mode:'内置示例模型', triCount: tris.length, grams: +(st.volumeCm3 * 1.24).toFixed(2), tris, demo: true };
}

/* ---------- Canvas 3D 预览渲染器 ---------- */
class ModelViewer {
  constructor(canvas, data) {
    this.c = canvas; this.ctx = canvas.getContext('2d');
    this.data = data || sampleModel(0);
    this.yaw = -0.6; this.pitch = 0.45; this.zoom = 1; this.auto = true;
    this.drag = null;
    this.bind();
    this.resize();
    this.loop();
  }
  setData(d) { this.data = d; }
  bind() {
    const c = this.c;
    c.addEventListener('pointerdown', e => { this.drag = {x:e.clientX, y:e.clientY}; this.auto = false; c.setPointerCapture(e.pointerId); });
    c.addEventListener('pointermove', e => {
      if (!this.drag) return;
      this.yaw += (e.clientX - this.drag.x) * 0.012;
      this.pitch = Math.max(-1.4, Math.min(1.4, this.pitch + (e.clientY - this.drag.y) * 0.010));
      this.drag = {x:e.clientX, y:e.clientY};
    });
    c.addEventListener('pointerup', () => this.drag = null);
    c.addEventListener('pointercancel', () => this.drag = null);
    c.addEventListener('wheel', e => { e.preventDefault(); this.zoom = Math.max(.45, Math.min(2.6, this.zoom * (e.deltaY > 0 ? .9 : 1.1))); }, {passive:false});
  }
  resize() {
    const r = this.c.getBoundingClientRect(), dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.c.width = Math.max(1, r.width * dpr); this.c.height = Math.max(1, r.height * dpr);
    this.w = r.width; this.h = r.height; this.dpr = dpr;
  }
  project(v, S, cx, cy) {
    const cyw = Math.cos(this.yaw), syw = Math.sin(this.yaw);
    const cp = Math.cos(this.pitch), sp = Math.sin(this.pitch);
    const x1 = v[0]*cyw + v[2]*syw, z1 = -v[0]*syw + v[2]*cyw;
    const y2 = v[1]*cp - z1*sp, z2 = v[1]*sp + z1*cp;
    const f = 4.2, k = f / (f + z2 * 0.9);
    return [cx + x1 * S * k, cy - y2 * S * k, z2];
  }
  frame() {
    const ctx = this.ctx, w = this.w, h = this.h, dpr = this.dpr;
    ctx.setTransform(dpr,0,0,dpr,0,0);
    ctx.clearRect(0,0,w,h);
    const cx = w/2, cy = h*0.53, S = Math.min(w,h) * 0.30 * this.zoom;
    // 地面网格
    ctx.lineWidth = 1;
    for (let i = -6; i <= 6; i++) {
      const g = 0.55;
      const p1 = this.project([i*g, -1.35, -6*g], S, cx, cy), p2 = this.project([i*g, -1.35, 6*g], S, cx, cy);
      const p3 = this.project([-6*g, -1.35, i*g], S, cx, cy), p4 = this.project([6*g, -1.35, i*g], S, cx, cy);
      ctx.strokeStyle = 'rgba(70,130,230,.13)';
      ctx.beginPath(); ctx.moveTo(p1[0],p1[1]); ctx.lineTo(p2[0],p2[1]); ctx.stroke();
      ctx.beginPath(); ctx.moveTo(p3[0],p3[1]); ctx.lineTo(p4[0],p4[1]); ctx.stroke();
    }
    const d = this.data;
    // 归一化
    let mn=[Infinity,Infinity,Infinity], mx=[-Infinity,-Infinity,-Infinity];
    const placeholder = boxTris(0,0,0,1.4,1.05,0.95);   // 无网格数据格式（STEP/3MF 等）用占位体
    const src = (d.tris && d.tris.length) ? d.tris.flat() : (d.points || placeholder.flat());
    src.forEach(v => v.forEach((x,k)=>{ if(x<mn[k])mn[k]=x; if(x>mx[k])mx[k]=x; }));
    const ctr = mn.map((v,i)=>(v+mx[i])/2), md = Math.max(...mx.map((v,i)=>v-mn[i])) || 1, sc = 2.1/md;
    const N = v => v.map((x,i)=>(x-ctr[i])*sc);

    if (d.points && (!d.tris || !d.tris.length)) {
      const step = Math.max(1, Math.floor(d.points.length/1400));
      ctx.fillStyle = 'rgba(110,200,255,.75)';
      for (let i=0;i<d.points.length;i+=step) {
        const p = this.project(N(d.points[i]), S, cx, cy);
        ctx.fillRect(p[0],p[1],1.6,1.6);
      }
    } else {
      let tris = d.tris && d.tris.length ? d.tris : placeholder;
      const step = Math.max(1, Math.floor(tris.length / 3600));
      const faces = [];
      for (let i = 0; i < tris.length; i += step) {
        const t = tris[i].map(N);
        const e1 = [t[1][0]-t[0][0], t[1][1]-t[0][1], t[1][2]-t[0][2]];
        const e2 = [t[2][0]-t[0][0], t[2][1]-t[0][1], t[2][2]-t[0][2]];
        const n = [e1[1]*e2[2]-e1[2]*e2[1], e1[2]*e2[0]-e1[0]*e2[2], e1[0]*e2[1]-e1[1]*e2[0]];
        const L = Math.hypot(...n) || 1; const nn = n.map(x=>x/L);
        const p = t.map(v => this.project(v, S, cx, cy));
        const depth = (p[0][2]+p[1][2]+p[2][2])/3;
        const lit = Math.max(0, nn[0]*-0.42 + nn[1]*-0.62 + nn[2]*-0.66);
        faces.push({p, lit, depth});
      }
      faces.sort((a,b)=>b.depth-a.depth);
      for (const f of faces) {
        const l = 0.30 + 0.70*f.lit;
        ctx.fillStyle = `hsl(${212 - 22*f.lit}, ${78+12*f.lit}%, ${24+42*l}%)`;
        ctx.strokeStyle = 'rgba(150,205,255,.16)'; ctx.lineWidth = .5;
        ctx.beginPath(); ctx.moveTo(f.p[0][0],f.p[0][1]);
        ctx.lineTo(f.p[1][0],f.p[1][1]); ctx.lineTo(f.p[2][0],f.p[2][1]); ctx.closePath();
        ctx.fill(); ctx.stroke();
      }
    }
    // 包围盒
    const B = [[mn[0],mn[1],mn[2]],[mx[0],mn[1],mn[2]],[mx[0],mx[1],mn[2]],[mn[0],mx[1],mn[2]],
               [mn[0],mn[1],mx[2]],[mx[0],mn[1],mx[2]],[mx[0],mx[1],mx[2]],[mn[0],mx[1],mx[2]]].map(N).map(v=>this.project(v,S,cx,cy));
    const E=[[0,1],[1,2],[2,3],[3,0],[4,5],[5,6],[6,7],[7,4],[0,4],[1,5],[2,6],[3,7]];
    ctx.strokeStyle='rgba(90,170,255,.34)'; ctx.lineWidth=1; ctx.setLineDash([4,4]);
    E.forEach(e=>{ ctx.beginPath(); ctx.moveTo(B[e[0]][0],B[e[0]][1]); ctx.lineTo(B[e[1]][0],B[e[1]][1]); ctx.stroke(); });
    ctx.setLineDash([]);
  }
  loop() {
    if (this.auto && !this.drag) this.yaw += 0.012;
    this.frame();
    this._t = requestAnimationFrame(() => this.loop());
  }
  destroy() { cancelAnimationFrame(this._t); }
}

/* ---------- 演示二维码（视觉模拟，正式版使用微信小程序码） ---------- */
function drawQR(canvas, seed, label) {
  const N = 29, S = 8, pad = 4, size = (N + pad*2) * S;
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  canvas.width = size*dpr; canvas.height = size*dpr;
  canvas.style.width = size+'px'; canvas.style.height = size+'px';
  const c = canvas.getContext('2d'); c.setTransform(dpr,0,0,dpr,0,0);
  c.fillStyle='#fff'; c.fillRect(0,0,size,size);
  let s = 0; for (const ch of String(seed)) s = (s*31 + ch.charCodeAt(0)) >>> 0;
  const rnd = () => { s = (s*1664525 + 1013904223) >>> 0; return s / 4294967296; };
  const isFinder = (x,y) => (x<7&&y<7)||(x>=N-7&&y<7)||(x<7&&y>=N-7);
  c.fillStyle='#0b2a5b';
  for (let y=0;y<N;y++) for (let x=0;x<N;x++) {
    if (isFinder(x,y)) continue;
    if (rnd() > .52) c.fillRect((x+pad)*S,(y+pad)*S,S-0.6,S-0.6);
  }
  const finder = (ox,oy) => {
    c.fillStyle='#0b2a5b'; c.fillRect((ox+pad)*S,(oy+pad)*S,7*S,7*S);
    c.fillStyle='#fff'; c.fillRect((ox+pad+1)*S,(oy+pad+1)*S,5*S,5*S);
    c.fillStyle='#1668ff'; c.fillRect((ox+pad+2)*S,(oy+pad+2)*S,3*S,3*S);
  };
  finder(0,0); finder(N-7,0); finder(0,N-7);
  // 中心 logo
  const cx=(N/2+pad)*S, cy=(N/2+pad)*S, r=4.2*S;
  c.fillStyle='#fff'; c.beginPath(); c.arc(cx,cy,r+2,0,7); c.fill();
  c.fillStyle='#1668ff'; c.beginPath(); c.arc(cx,cy,r,0,7); c.fill();
  c.fillStyle='#fff'; c.font='bold '+(S*1.5)+'px sans-serif'; c.textAlign='center'; c.textBaseline='middle';
  c.fillText('速', cx, cy);
  if (label) { c.fillStyle='#0b2a5b'; c.font='bold '+(S*1.1)+'px sans-serif'; c.fillText(label, size/2, size-2); }
}

/* ---------- SVG 图表 ---------- */
function lineChart(labels, series) {
  const W=680,H=190,PL=40,PR=16,PT=16,PB=26, iw=W-PL-PR, ih=H-PT-PB;
  const max = Math.max(...series.flatMap(s=>s.data)) * 1.15 || 1;
  const x = i => PL + i/(labels.length-1)*iw;
  const y = v => PT + ih - v/max*ih;
  let g='';
  for(let k=0;k<=4;k++){
    const gy=PT+ih-k/4*ih;
    g+=`<line x1="${PL}" y1="${gy}" x2="${W-PR}" y2="${gy}" stroke="#edf2fa" stroke-width="1"/>`;
    g+=`<text x="${PL-7}" y="${gy+3}" text-anchor="end" font-size="9" fill="#8798b8">${Math.round(max*k/4)}</text>`;
  }
  labels.forEach((l,i)=>{ g+=`<text x="${x(i)}" y="${H-7}" text-anchor="middle" font-size="9" fill="#8798b8">${l}</text>`; });
  series.forEach((s,si)=>{
    const pts=s.data.map((v,i)=>`${x(i)},${y(v)}`).join(' ');
    if(s.fill) g+=`<polygon points="${PL},${PT+ih} ${pts} ${x(labels.length-1)},${PT+ih}" fill="url(#grad${si})" opacity=".5"/>`;
    g+=`<polyline points="${pts}" fill="none" stroke="${s.color}" stroke-width="2.2" stroke-linejoin="round" stroke-linecap="round"/>`;
    s.data.forEach((v,i)=>{ g+=`<circle cx="${x(i)}" cy="${y(v)}" r="3" fill="#fff" stroke="${s.color}" stroke-width="2"/>`; });
  });
  const defs = series.map((s,i)=>`<linearGradient id="grad${i}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="${s.color}" stop-opacity=".35"/><stop offset="1" stop-color="${s.color}" stop-opacity="0"/></linearGradient>`).join('');
  return `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none"><defs>${defs}</defs>${g}</svg>`;
}
function donut(items) {
  const total = items.reduce((s,i)=>s+i.value,0) || 1;
  let a=-Math.PI/2, g='';
  const cx=90,cy=90,r=64,ir=42;
  items.forEach(it=>{
    const ang=it.value/total*Math.PI*2, b=a+ang;
    const p=(rad,t)=>[cx+Math.cos(t)*rad, cy+Math.sin(t)*rad];
    const A=p(r,a),B=p(r,b),C=p(ir,b),D=p(ir,a);
    const large=ang>Math.PI?1:0;
    g+=`<path d="M${A[0]} ${A[1]} A${r} ${r} 0 ${large} 1 ${B[0]} ${B[1]} L${C[0]} ${C[1]} A${ir} ${ir} 0 ${large} 0 ${D[0]} ${D[1]} Z" fill="${it.color}"/>`;
    a=b;
  });
  return `<svg viewBox="0 0 180 180" style="width:170px;height:170px">${g}<text x="90" y="86" text-anchor="middle" font-size="21" font-weight="750" fill="#0d1b3a">${total}</text><text x="90" y="103" text-anchor="middle" font-size="9" fill="#8798b8">订单数</text></svg>`;
}
