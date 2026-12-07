/* =========================================================
   速立印 app.js · 三端界面与业务联动
   ========================================================= */

const State = {
  view: 'client',
  sessionNewOrders: 0,
  sessionNewAmount: 0,
  client: {
    tab: 'home', step: 1, files: [], orderFilter: 'all', lastOrder: null,
    opt: { craft:'FDM', material:'PLA', color:'白色', layer:0.2, fill:20, qty:1, post:[], rush:'次日达', delivery:'pickup' },
    shopId: 'S01', contact:'', phone:'', address:'', remark:'', invoice:false, previewIdx:0
  },
  admin: { page:'dash', status:'all', craft:'all', shop:'all', keyword:'' },
  shop: { page:'dash', shopId:'S01', status:'all' }
};
let PV = null;

const fmtSize = b => b > 1048576 ? (b/1048576).toFixed(1)+' MB' : (b/1024).toFixed(0)+' KB';
const shopById = id => DB.shops.find(s => s.id === id) || DB.shops[0];
const cfg = () => DB.config;
const curQuote = () => quote(cfg(), State.client.files, State.client.opt);

/* ---------------- 框架 ---------------- */
function render() {
  $$('#gbSwitch .sw').forEach(b => b.classList.toggle('active', b.dataset.view === State.view));
  const stage = $('#stage');
  if (PV) { try { PV.destroy(); } catch(e){} PV = null; }
  if (State.view === 'client') stage.innerHTML = renderClient();
  else if (State.view === 'admin') stage.innerHTML = renderAdmin();
  else stage.innerHTML = renderShop();
  hydrate();
}
function setView(v) { State.view = v; render(); window.scrollTo({top:0,behavior:'smooth'}); }
function hydrate() {
  $$('canvas[data-thumb]').forEach(c => {
    const d = State.client.files[+c.dataset.thumb];
    if (!d) return;
    const v = new ModelViewer(c, d); v.auto = false; v.destroy();
  });
  $$('canvas[data-qr]').forEach(c => drawQR(c, c.dataset.qr, '速立印 · 扫码下单'));
}
function tick() {
  const d = new Date();
  const w = ['日','一','二','三','四','五','六'][d.getDay()];
  const el = $('#gbClock');
  if (el) el.textContent = `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())} 周${w} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/* =========================================================
   一、客户小程序端
   ========================================================= */
function renderClient() {
  const c = State.client, t = c.tab;
  const titles = { home:'速立印', quote:'在线即时报价', orders:'我的订单', mine:'个人中心', success:'下单成功' };
  const body = t === 'home' ? clientHome() : t === 'quote' ? clientQuote() : t === 'orders' ? clientOrders() : t === 'mine' ? clientMine() : clientSuccess();
  const showBar = t === 'quote' && c.step < 3;
  const bar = showBar ? priceBarHtml() : '';
  return `<div class="client-stage">
    <div class="phone-shell"><div class="phone-screen">
      <div class="phone-notch"></div>
      <div class="p-status"><span>9:41</span><span>▮▮▮ &nbsp; 100%</span></div>
      <div class="p-nav"><b>${titles[t]}</b>${t==='quote'?'<span class="p-right" onclick="showPriceRule()">价格说明</span>':''}${t==='orders'?'<span class="p-right" onclick="toast(\'全部订单已同步云端\')">同步</span>':''}</div>
      <div class="p-body" id="pBody" style="${showBar?'padding-bottom:158px':''}">${body}</div>
      ${bar}
      <div class="p-tabbar">
        ${[['home','⌂','首页'],['quote','⬡','报价下单'],['orders','▤','订单'],['mine','◉','我的']].map(([k,i,n])=>`<button class="${t===k?'active':''}" onclick="setClientTab('${k}')"><span class="tb-i">${i}</span>${n}</button>`).join('')}
      </div>
      <div class="p-home-indicator"></div>
    </div></div>
    <div class="client-side">${clientSide()}</div>
  </div>`;
}
function setClientTab(k) { State.client.tab = k; if (k==='quote' && State.client.step===3) State.client.step=1; render(); }

function clientSide() {
  const c = State.client, q = curQuote();
  return `<div class="side-t">速立印 · 客户小程序</div>
  <div class="side-d">面向高校学生、硬件创业公司与个人创客。扫码上传 3D 图纸 → 自动解析克重 → 即时报价 → 工厂生产 → 快递或到店取件。</div>
  <div class="side-block"><h4><span class="n">1</span> 本端核心能力</h4>
    <ul class="side-list">
      <li>stl / stp / step / obj / matpart / 3mf 六类格式</li>
      <li>单次 ≤ 20 个文件，单个 ≤ 100 MB</li>
      <li>上传后实时 3D 预览，可旋转 / 缩放检查模型</li>
      <li>STL / OBJ 由前端真实解析三角面体积换算克重</li>
      <li>FDM 0.20 元/克 · 光固化 0.40 元/克</li>
      <li>工艺、材料、层高、填充率、后处理全参数计价</li>
    </ul></div>
  <div class="side-block"><h4><span class="n">2</span> 当前会话实时数据</h4>
    <div class="kv"><span>已上传模型</span><b>${c.files.length} 个</b></div>
    <div class="kv"><span>工艺</span><b>${c.opt.craft==='FDM'?'FDM 熔融沉积':'光固化 SLA'}</b></div>
    <div class="kv"><span>估算总克重</span><b>${q.totalGrams} g</b></div>
    <div class="kv"><span>即时报价</span><b class="blue">${money(q.total)}</b></div>
    <div class="kv"><span>本会话新下单</span><b>${State.sessionNewOrders} 单</b></div>
  </div>
  <div class="side-block"><h4><span class="n">3</span> 三端联动提示</h4>
    <div class="side-d" style="margin:0">在这里提交订单后，切换到「运营后台 → 订单管理」可看到新订单进入待派单池；切换到「图文店平台」可看到对应店铺的接单记录。后台修改价格后，本端报价会立即重算。</div>
  </div>
  <div class="side-block"><h4><span class="n">4</span> 交付承诺</h4>
    <div class="side-d" style="margin:0">成都市域内，联网闲置产能就近派单：<b class="blue">当天达 / 次日达</b>。产品可快递至指定位置，也可送至合作图文店自提。</div>
  </div>`;
}

/* ---------- 首页 ---------- */
function clientHome() {
  const cfgd = cfg();
  return `<div class="p-hero">
    <span class="h-tag">成都 · 3D 打印产能共享平台</span>
    <h2>上传图纸<br>即刻出价 · 当天交付</h2>
    <p>连接闲置工厂产能与传统图文店，打样不必等一周。</p>
    <div class="h-btns"><button onclick="setClientTab('quote')">立即报价下单</button><button class="out" onclick="showPriceRule()">查看价格</button></div>
  </div>
  <div class="p-sec"><div class="p-sec-t">快捷服务 <small>全流程线上化</small></div>
    <div class="p-quick">
      ${[['⬡','一键报价','quote'],['◈','工艺对比','craft'],['▤','订单追踪','orders'],['⌖','附近门店','shops']].map(([i,n,a])=>`<button onclick="homeAct('${a}')"><span class="q-i">${i}</span><b>${n}</b></button>`).join('')}
    </div></div>
  <div class="p-sec"><div class="p-sec-t">选择工艺 <small>按克计价 · 透明无隐形费</small></div>
    <div class="p-craft">
      <div class="cf pick" onclick="chooseCraft('FDM')"><div class="cf-i">▤</div><b>FDM 熔融沉积</b><div class="cf-p">${cfgd.priceFDM.toFixed(2)}<small> 元 / 克</small></div><p>PLA / ABS / PETG<br>结构件 · 快速验证</p></div>
      <div class="cf" onclick="chooseCraft('SLA')"><div class="cf-i">◈</div><b>光固化 SLA</b><div class="cf-p">${cfgd.priceSLA.toFixed(2)}<small> 元 / 克</small></div><p>精细树脂 · 高表面质量<br>手板 · 外观件</p></div>
    </div></div>
  <div class="p-sec"><div class="p-sec-t">服务流程 <small>最快当日 18:00 前</small></div>
    <div class="p-card">
      ${[['① 上传模型','到店扫码或直接打开小程序，拖拽上传 3D 图纸'],['② 即时报价','自动解析体积克重，按工艺实时算价'],['③ 工厂生产','平台匹配闲置产能，就近派单打印'],['④ 快递 / 自提','送达成都指定地址或合作图文店']].map(([a,b])=>`<div class="sl" style="border-bottom:1px solid var(--line2);padding:9px 0"><div class="sl-i">✓</div><div class="sl-t"><b>${a}</b><p>${b}</p></div></div>`).join('')}
    </div></div>
  <div class="p-sec"><div class="p-sec-t">附近合作图文店 <small>成都 · 到店扫码 / 自提</small></div>
    ${DB.shops.slice(0,3).map(s=>`<div class="p-card row between"><div><b style="font-size:11.5px">${esc(s.name)}</b><div class="small muted" style="margin-top:3px">${s.area} · ${esc(s.addr)}</div></div><span class="tag ${s.status==='营业中'?'green':'gray'}">${s.status}</span></div>`).join('')}
  </div>
  <div class="p-sec"><div class="p-card" style="background:linear-gradient(120deg,#eaf2ff,#f6faff)">
    <div class="row"><span style="font-size:20px;color:var(--blue)">◈</span><div><b style="font-size:12px">为什么能做到当天 / 次日交付？</b><div class="small muted" style="margin-top:4px;line-height:1.6">成都本地 5 家联网工厂、共 100+ 台闲置设备，按工艺与距离智能派单，无需排队等排产。</div></div></div>
  </div></div>`;
}
function homeAct(a) {
  if (a === 'quote') setClientTab('quote');
  else if (a === 'orders') setClientTab('orders');
  else if (a === 'craft') showModalInfo('工艺对比', `<div class="grid" style="grid-template-columns:1fr 1fr">
    <div class="card"><div class="card-b"><span class="tag blue">FDM</span><div class="mt12 strong">${cfg().priceFDM.toFixed(2)} 元 / 克</div><div class="small muted mt8">熔融沉积成型，适合结构件、装配验证、夹具。材料：PLA / PLA+ / ABS / PETG / TPU。层高 0.1~0.3mm，填充率可调。</div></div></div>
    <div class="card"><div class="card-b"><span class="tag purple">光固化 SLA</span><div class="mt12 strong">${cfg().priceSLA.toFixed(2)} 元 / 克</div><div class="small muted mt8">光敏树脂固化，表面精细、尺寸稳定，适合外观手板、展示件。材料：标准 / 韧性 / 耐高温 / 透明树脂。</div></div></div>
  </div><div class="divider"></div><div class="small muted">两种工艺均按模型实际体积换算克重计价，起步价 ${money(cfg().startFee)} / 件，后处理与加急费用在下单前全部明示。</div>`);
  else showModalInfo('附近合作图文店', DB.shops.map(s=>`<div class="stat-line"><div class="sl-n">⌖</div><div class="sl-t"><b>${esc(s.name)}</b><div class="small muted">${s.area} · ${esc(s.addr)}</div></div><span class="tag ${s.status==='营业中'?'green':'gray'}">${s.status}</span></div>`).join(''));
}
function chooseCraft(k) { State.client.opt.craft = k; State.client.opt.material = k==='FDM' ? 'PLA' : '标准树脂'; setClientTab('quote'); toast('已选择 ' + (k==='FDM'?'FDM 熔融沉积':'光固化 SLA')); }
function showModalInfo(t, body) { openModal(t, body, `<button class="btn primary" onclick="closeModal()">知道了</button>`); }
function showPriceRule() {
  const c = cfg();
  openModal('计价规则说明', `<div class="small muted mb12">所有价格在下单前一次性明示，无隐形费用。后台可统一调价，客户端实时同步。</div>
  <table><thead><tr><th>费用项</th><th>规则</th><th>金额</th></tr></thead><tbody>
    <tr><td>材料费（FDM）</td><td>模型克重 × 单价 × 数量 × 材料系数 × 精度系数</td><td class="strong blue">${c.priceFDM.toFixed(2)} 元/克</td></tr>
    <tr><td>材料费（光固化）</td><td>同上，树脂密度单独换算</td><td class="strong blue">${c.priceSLA.toFixed(2)} 元/克</td></tr>
    <tr><td>起步价</td><td>每个模型每件</td><td>${money(c.startFee)} / 件</td></tr>
    <tr><td>后处理</td><td>按需勾选</td><td>${c.post.map(p=>p.name+' '+money(p.price)).join('、')}</td></tr>
    <tr><td>加急费</td><td>当天达 / 次日达</td><td>${money(c.rush['当天达'])} / ${money(c.rush['次日达'])}</td></tr>
    <tr><td>配送</td><td>到店自提 / 快递</td><td>${money(c.express.pickup)} / ${money(c.express.express)}</td></tr>
  </tbody></table>
  <div class="divider"></div><div class="small muted">克重由 STL / OBJ 三角面体积换算（材料密度 × 外壳与填充系数）；STEP / STP / 3MF / MATPART 为前端预估，工厂端切片引擎复核后多退少补。</div>`,
  `<button class="btn primary" onclick="closeModal()">明白了</button>`);
}

/* ---------- 报价下单页 ---------- */
function clientQuote() {
  const c = State.client, o = c.opt, q = curQuote();
  const steps = [['1','上传模型'],['2','设置参数'],['3','确认下单']];
  let body = `<div class="p-steps">${steps.map((s,i)=>`<div class="st ${c.step===i+1?'active':c.step>i+1?'done':''}"><div class="n">${c.step>i+1?'✓':s[0]}</div>${s[1]}</div>${i<2?'<span class="arw">›</span>':''}`).join('')}</div>`;
  if (c.step === 1) body += quoteStep1(q);
  else if (c.step === 2) body += quoteStep2(q);
  else body += quoteStep3(q);
  return body;
}
function quoteStep1(q) {
  const c = State.client, cg = cfg();
  return `<div class="drop" id="dropZone" onclick="$('#fileInput').click()">
    <div class="d-i">⬆</div><b>点击或拖拽上传 3D 图纸</b>
    <p>支持 ${cg.formats.join(' / ')}<br>单次最多 ${cg.maxFiles} 个文件 · 单个不超过 ${cg.maxSizeMB} MB</p>
    <button class="btn primary sm mt12" onclick="event.stopPropagation();$('#fileInput').click()">选择文件</button>
  </div>
  <input type="file" id="fileInput" multiple accept=".stl,.stp,.step,.obj,.matpart,.3mf" style="display:none" onchange="handleFiles(this.files)">
  ${c.files.length ? `<div class="p-sec-t" style="margin:14px 12px 8px">已上传 ${c.files.length} 个模型 <small>点击缩略图可 3D 检查</small></div>${c.files.map((f,i)=>fileRow(f,i)).join('')}` : ''}
  <div class="p-sec"><div class="p-sec-t">没有带文件？<small>用示例模型体验完整流程</small></div>
    <div class="row wrap" style="gap:6px">${SAMPLES.map((s,i)=>`<button class="chip" onclick="addSample(${i})">+ ${esc(s.name.replace('_示例.stl',''))}</button>`).join('')}</div></div>
  <div class="p-sec"><div class="p-sec-t">模型自检提示 <small>上传前请确认</small></div>
    <div class="p-card small muted" style="line-height:1.9">
      · 模型需为封闭水密网格，破面 / 法线反向会影响克重<br>
      · 单位默认 mm，请在导出时确认缩放比例<br>
      · 薄壁件建议壁厚 ≥ 0.8mm（FDM）/ 0.5mm（光固化）<br>
      · STEP / 3MF 等格式为预估价，工厂端切片复核后多退少补
    </div></div>
  <div class="p-sec"><div class="p-card between"><div><b style="font-size:11.5px">预估报价</b><div class="small muted mt8">${c.files.length?`${c.files.length} 个模型 · ${q.totalGrams} g`:'上传模型后自动计算'}</div></div><div class="strong blue" style="font-size:19px">${money(q.total)}</div></div></div>
  <div style="padding:0 12px"><button class="btn primary block lg" ${c.files.length?'':'disabled'} onclick="setStep(2)">下一步 · 设置工艺参数 →</button></div>`;
}
function fileRow(f, i) {
  return `<div class="file-row">
    <div class="file-thumb" onclick="openPreview(${i})" title="点击 3D 预览"><canvas data-thumb="${i}"></canvas></div>
    <div class="file-info"><b>${esc(f.name)}</b><div class="f-meta">
      <span class="tag blue">${esc(f.ext.toUpperCase())}</span><span>${fmtSize(f.size)}</span><span>${esc(f.mode)}</span>
    </div><div class="f-meta" style="color:var(--blue)">约 ${f.grams} g · ${f.volumeCm3} cm³ · ${f.dims.join('×')} mm</div></div>
    <button class="f-del" onclick="delFile(${i})">×</button>
  </div>`;
}
function quoteStep2(q) {
  const c = State.client, o = c.opt, cg = cfg();
  const mats = o.craft==='FDM' ? ['PLA','PLA+','ABS','PETG','TPU'] : ['标准树脂','韧性树脂','耐高温树脂','透明树脂'];
  const colors = ['白色','黑色','灰色','红色','蓝色','透明'];
  return `<div class="p-sec-t" style="margin:12px 12px 4px">工艺与材料 <small>修改后报价实时刷新</small></div>
  <div class="opt-group">
    <h4>打印工艺</h4>
    <div class="chips">${[['FDM','FDM 熔融沉积 · '+cg.priceFDM.toFixed(2)+' 元/克'],['SLA','光固化 SLA · '+cg.priceSLA.toFixed(2)+' 元/克']].map(([k,n])=>`<button class="chip ${o.craft===k?'active':''}" onclick="setOpt('craft','${k}',1)">${n}</button>`).join('')}</div>
    <div class="divider"></div>
    <h4>材料</h4><div class="chips">${mats.map(m=>`<button class="chip ${o.material===m?'active':''}" onclick="setOpt('material','${m}',1)">${m}</button>`).join('')}</div>
    <div class="divider"></div>
    <h4>颜色</h4><div class="chips">${colors.map(k=>`<button class="chip ${o.color===k?'active':''}" onclick="setOpt('color','${k}')">${k}</button>`).join('')}</div>
  </div>
  <div class="opt-group">
    <h4>精度与数量</h4>
    <div class="opt-row"><span class="o-l">层高 / 精度</span><div class="chips" style="margin:0">${[0.1,0.2,0.3].map(v=>`<button class="chip ${o.layer===v?'active':''}" onclick="setOpt('layer',${v},1)">${v} mm</button>`).join('')}</div></div>
    <div class="opt-row"><span class="o-l">填充率</span><div class="chips" style="margin:0">${[10,20,50,100].map(v=>`<button class="chip ${o.fill===v?'active':''}" onclick="setOpt('fill',${v},1)">${v}%</button>`).join('')}</div></div>
    <div class="opt-row"><span class="o-l">每个模型打印数量</span><div class="row"><button class="btn sm" onclick="setQty(-1)">−</button><b class="mono" style="min-width:22px;text-align:center">${o.qty}</b><button class="btn sm" onclick="setQty(1)">+</button></div></div>
  </div>
  <div class="opt-group">
    <h4>后处理（可选）</h4>
    <div class="chips">${cg.post.map(p=>`<button class="chip ${o.post.includes(p.key)?'active':''}" onclick="togglePost('${p.key}')">${p.name} +${money(p.price)}</button>`).join('')}</div>
  </div>
  <div class="opt-group">
    <h4>交付时效与方式</h4>
    <div class="opt-row"><span class="o-l">时效</span><div class="chips" style="margin:0">${['次日达','当天达'].map(k=>`<button class="chip ${o.rush===k?'active':''}" onclick="setOpt('rush','${k}',1)">${k}${cfg().rush[k]?' +'+money(cfg().rush[k]):''}</button>`).join('')}</div></div>
    <div class="opt-row"><span class="o-l">收货</span><div class="chips" style="margin:0">${[['pickup','到店自提'],['express','快递配送 +'+money(cfg().express.express)]].map(([k,n])=>`<button class="chip ${o.delivery===k?'active':''}" onclick="setOpt('delivery','${k}',1)">${n}</button>`).join('')}</div></div>
  </div>
  <div class="p-sec"><div class="p-card"><div class="between mb8"><b style="font-size:12px">费用明细</b><span class="tag blue">实时计算</span></div>
    ${feeRows(q)}
    <div class="divider"></div>
    <div class="between"><b style="font-size:12px">合计</b><b style="font-size:17px;color:var(--red)">${money(q.total)}</b></div>
  </div></div>
  <div class="row" style="padding:0 12px;gap:8px"><button class="btn" style="flex:0 0 90px" onclick="setStep(1)">← 上一步</button><button class="btn primary" style="flex:1" onclick="setStep(3)">确认下单 →</button></div>`;
}
function feeRows(q) {
  return `<div class="p-detail-list">
    <div class="dl"><span>材料费（${q.totalGrams} g × ${q.unit.toFixed(2)} 元/克）</span><b>${money(q.materialFee)}</b></div>
    <div class="dl"><span>起步价 / 开机费</span><b>${money(q.startFee)}</b></div>
    <div class="dl"><span>后处理</span><b>${money(q.postFee)}</b></div>
    <div class="dl"><span>加急费</span><b>${money(q.rushFee)}</b></div>
    <div class="dl"><span>配送费</span><b>${money(q.expressFee)}</b></div>
  </div>`;
}
function quoteStep3(q) {
  const c = State.client, o = c.opt;
  const s = c.files.length ? c.files[0] : null;
  return `<div class="p-sec"><div class="p-card">
    <div class="between mb12"><b style="font-size:12px">模型清单（${c.files.length}）</b><button class="btn sm" onclick="setStep(1)">修改</button></div>
    ${c.files.map(f=>`<div class="dl" style="display:flex;justify-content:space-between;font-size:11px;padding:6px 0;border-bottom:1px dashed var(--line2)"><span>${esc(f.name)} × ${o.qty}</span><b>${f.grams} g</b></div>`).join('')}
    <div class="small muted mt8">${o.craft==='FDM'?'FDM 熔融沉积':'光固化 SLA'} · ${o.material} ${o.color} · ${o.layer}mm · 填充 ${o.fill}%</div>
  </div></div>
  <div class="p-sec"><div class="p-card">
    <div class="between mb12"><b style="font-size:12px">收货方式</b><span class="tag green">${o.rush}</span></div>
    <div class="chips mb12">${[['pickup','到合作图文店自提'],['express','快递送到指定地址']].map(([k,n])=>`<button class="chip ${o.delivery===k?'active':''}" onclick="setOpt('delivery','${k}',1)">${n}</button>`).join('')}</div>
    ${o.delivery==='pickup' ? `<label class="fld">选择自提门店（成都）</label><select class="inp" onchange="setField('shopId',this.value)">${DB.shops.map(x=>`<option value="${x.id}" ${c.shopId===x.id?'selected':''}>${esc(x.name)} · ${x.area}</option>`).join('')}</select><div class="small muted mt8">${esc(shopById(c.shopId).addr)}</div>`
      : `<label class="fld">收货地址</label><textarea class="inp" placeholder="请输入成都市内详细收货地址" oninput="setField('address',this.value)">${esc(c.address)}</textarea>`}
  </div></div>
  <div class="p-sec"><div class="p-card">
    <div class="between mb12"><b style="font-size:12px">联系人</b></div>
    <div class="field"><input class="inp" placeholder="姓名 / 称呼" value="${esc(c.contact)}" oninput="setField('contact',this.value)"></div>
    <div class="field" style="margin-bottom:0"><input class="inp" placeholder="手机号码" value="${esc(c.phone)}" oninput="setField('phone',this.value)"></div>
    <div class="field mt12" style="margin-bottom:0"><input class="inp" placeholder="备注（装配公差、颜色要求等，选填）" value="${esc(c.remark)}" oninput="setField('remark',this.value)"></div>
    <label class="chk mt12"><input type="checkbox" ${c.invoice?'checked':''} onchange="setField('invoice',this.checked)"> 需要开具电子发票</label>
  </div></div>
  <div class="p-sec"><div class="p-card">
    <div class="between mb8"><b style="font-size:12px">费用合计</b><span class="tag orange">预计 ${o.rush==='当天达'?'今日 18:00 前':'次日 12:00 前'}交付</span></div>
    ${feeRows(q)}<div class="divider"></div>
    <div class="between"><b>应付金额</b><b style="font-size:19px;color:var(--red)">${money(q.total)}</b></div>
  </div></div>
  <div style="padding:0 12px"><button class="btn primary block lg" onclick="submitOrder()">提交订单并支付 ${money(q.total)}</button>
  <div class="small muted center mt8">支付后平台将自动派单至成都联网工厂</div></div>`;
}
function priceBarHtml() {
  const q = curQuote(), c = State.client;
  return `<div class="price-bar">
    <div class="pb-top"><div><div class="small muted">${c.files.length?`${c.files.length} 个模型 · ${q.totalGrams} g · ${c.opt.craft==='FDM'?'FDM':'光固化'}`:'上传模型后自动报价'}</div>
      <div class="pb-total"><small>¥</small>${q.total.toFixed(2)}</div></div>
      <button class="btn sm" onclick="showFeeDetail()">费用明细</button></div>
    <div class="pb-detail">${c.opt.rush} · ${c.opt.delivery==='pickup'?'到店自提':'快递配送'} · 单价 ${q.unit.toFixed(2)} 元/克</div>
    <div class="pb-actions"><button class="btn" onclick="setStep(1)">返回上传</button>
      <button class="btn primary" ${c.files.length?'':'disabled'} onclick="setStep(${c.step===1?2:3})">${c.step===1?'设置参数 →':'确认下单 →'}</button></div>
  </div>`;
}
function showFeeDetail() {
  const q = curQuote();
  openModal('费用明细', `<div class="small muted mb12">按模型实际克重计价，后台调价后本页实时同步。</div>
    <table><thead><tr><th>项目</th><th>计算依据</th><th style="text-align:right">金额</th></tr></thead><tbody>
    <tr><td>材料费</td><td>${q.totalGrams} g × ${q.unit.toFixed(2)} 元/克 × 材料系数 ${q.mf} × 精度系数 ${q.lf}</td><td style="text-align:right" class="strong">${money(q.materialFee)}</td></tr>
    <tr><td>起步价</td><td>${State.client.files.length} 个模型 × ${State.client.opt.qty} 件</td><td style="text-align:right">${money(q.startFee)}</td></tr>
    <tr><td>后处理</td><td>${State.client.opt.post.length} 项</td><td style="text-align:right">${money(q.postFee)}</td></tr>
    <tr><td>加急费</td><td>${State.client.opt.rush}</td><td style="text-align:right">${money(q.rushFee)}</td></tr>
    <tr><td>配送费</td><td>${State.client.opt.delivery==='pickup'?'到店自提':'快递配送'}</td><td style="text-align:right">${money(q.expressFee)}</td></tr>
    <tr><td class="strong">合计</td><td></td><td style="text-align:right" class="strong red">${money(q.total)}</td></tr>
    </tbody></table><div class="divider"></div><div class="small muted">填充系数 ${q.weightFactor.toFixed(2)}（外壳 + 填充切片经验值），三角面 ${num(q.totalTri)} 个。</div>`,
    `<button class="btn primary" onclick="closeModal()">关闭</button>`);
}

/* ---------- 客户端动作 ---------- */
function setStep(n) { State.client.step = n; render(); }
function setOpt(k, v, needRender) { State.client.opt[k] = v; if (k==='craft') State.client.opt.material = v==='FDM'?'PLA':'标准树脂'; if (needRender) render(); }
function setQty(d) { State.client.opt.qty = Math.max(1, Math.min(50, State.client.opt.qty + d)); render(); }
function togglePost(k) { const a = State.client.opt.post; const i = a.indexOf(k); i>=0 ? a.splice(i,1) : a.push(k); render(); }
function setField(k, v) { State.client[k] = v; if (k==='delivery') { State.client.opt.delivery = v; render(); } }
function delFile(i) { State.client.files.splice(i,1); render(); toast('已移除模型'); }
function addSample(i) {
  if (State.client.files.length >= cfg().maxFiles) return toast('单次最多 20 个文件', false);
  State.client.files.push({ id: uid('F'), ...sampleModel(i) });
  render(); toast('示例模型已加入，报价已更新');
}
async function handleFiles(list) {
  const fs = Array.from(list), cg = cfg(); let added = 0;
  for (const f of fs) {
    if (State.client.files.length >= cg.maxFiles) { toast(`单次最多上传 ${cg.maxFiles} 个文件`, false); break; }
    const ext = f.name.split('.').pop().toLowerCase();
    if (!cg.formats.includes(ext)) { toast(`不支持 .${ext} 格式`, false); continue; }
    if (f.size > cg.maxSizeMB * 1024 * 1024) { toast(`${f.name} 超过 ${cg.maxSizeMB} MB`, false); continue; }
    let p = null;
    try {
      if (ext === 'stl') p = parseSTL(await f.arrayBuffer());
      else if (ext === 'obj') p = parseOBJ(await f.text());
      else p = estimateOther(f, ext);
    } catch(e) { console.warn(e); }
    if (!p) { toast(`${f.name} 解析失败，请检查文件`, false); continue; }
    State.client.files.push({ id: uid('F'), name: f.name, size: f.size, ext, ...p });
    added++;
  }
  render();
  if (added) toast(`已解析 ${added} 个模型，即时报价已生成`);
}
function openPreview(i) {
  const f = State.client.files[i]; if (!f) return;
  State.client.previewIdx = i;
  openModal('模型实时预览 · ' + esc(f.name), `
    <div class="viewer" style="height:360px">
      <canvas id="pvCanvas"></canvas>
      <div class="v-hud"><b>${esc(f.name)}</b><br>${esc(f.mode)}<br>三角面 ${num(f.triCount)} · ${esc(f.dims.join(' × '))} mm</div>
      <div class="v-tools"><button title="自动旋转" onclick="pvAct('auto')">⟳</button><button title="放大" onclick="pvAct('in')">＋</button><button title="缩小" onclick="pvAct('out')">－</button><button title="重置视角" onclick="pvAct('reset')">⌂</button></div>
      <div class="v-tip">按住拖拽旋转 · 滚轮缩放 · 检查模型朝向、破面与尺寸</div>
    </div>
    <div class="grid mt12" style="grid-template-columns:repeat(4,1fr)">
      ${[['包围尺寸', f.dims.join('×')+' mm'],['模型体积', f.volumeCm3+' cm³'],['估算克重', f.grams+' g'],['三角面数', num(f.triCount)]].map(([a,b])=>`<div class="card"><div class="card-b center" style="padding:12px"><div class="small muted">${a}</div><div class="strong mt8" style="font-size:13px">${b}</div></div></div>`).join('')}
    </div>
    <div class="small muted mt12">提示：预览用于核对是否上传错模型、朝向是否正确、有无明显破面。克重按封闭网格体积换算，STEP / 3MF 等格式以工厂端切片复核为准。</div>`,
    `<button class="btn" onclick="closePreview()">关闭</button><button class="btn primary" onclick="closePreview();setStep(2)">确认无误 · 设置参数</button>`, true);
  PV = new ModelViewer($('#pvCanvas'), f);
  const mask = $('.mask'); if (mask) mask.setAttribute('onclick', "if(event.target===this)closePreview()");
}
function pvAct(a) {
  if (!PV) return;
  if (a==='auto') { PV.auto = !PV.auto; toast(PV.auto?'已开启自动旋转':'已暂停自动旋转'); }
  if (a==='in') PV.zoom = Math.min(2.6, PV.zoom*1.18);
  if (a==='out') PV.zoom = Math.max(.45, PV.zoom/1.18);
  if (a==='reset') { PV.yaw=-0.6; PV.pitch=.45; PV.zoom=1; PV.auto=true; }
}
function closePreview() { if (PV) { PV.destroy(); PV=null; } closeModal(); }

function submitOrder() {
  const c = State.client, o = c.opt, q = curQuote();
  if (!c.files.length) return toast('请先上传模型', false);
  if (!c.contact.trim()) return toast('请填写联系人', false);
  if (!/^1\d{10}$/.test(c.phone.trim())) return toast('请填写正确的 11 位手机号', false);
  if (o.delivery==='express' && !c.address.trim()) return toast('请填写收货地址', false);
  const s = shopById(c.shopId);
  const ord = {
    id: uid('SLY'), customer: c.contact, customerId:'C-NEW', customerType:'小程序新客', phone: c.phone.replace(/(\d{3})\d{4}(\d{4})/,'$1****$2'),
    shopId: s.id, shopName: s.name, factoryId:null, factoryName:'',
    craft:o.craft, material:o.material+' '+o.color,
    files: c.files.map(f=>({ name:f.name, grams:f.grams, tris:f.triCount, volume:f.volumeCm3, dims:f.dims.join('×')+' mm' })),
    grams:q.totalGrams, qty:o.qty, amount:q.total, matFee:q.materialFee,
    fee:{ material:q.materialFee, start:q.startFee, post:q.postFee, rush:q.rushFee, express:q.expressFee },
    delivery:o.delivery, address: o.delivery==='express'?c.address:(s.name+'（到店自提）'),
    rush:o.rush, status:'pending', createdAt:nowStr(), eta: o.rush==='当天达'?'今日 18:00 前':'次日 12:00 前',
    pickupCode: String(Math.floor(rand(100000,999999))), remark:c.remark, invoice:c.invoice, layer:o.layer, fill:o.fill, postNames:o.post.map(k=>(cfg().post.find(p=>p.key===k)||{}).name).filter(Boolean)
  };
  DB.orders.unshift(ord);
  State.sessionNewOrders++; State.sessionNewAmount += q.total;
  State.client.lastOrder = ord; State.client.tab = 'success'; State.client.step = 1;
  render();
  toast('下单成功，平台正在智能派单');
}
function clientSuccess() {
  const o = State.client.lastOrder; if (!o) return '';
  return `<div class="p-sec" style="margin-top:28px"><div class="p-card center" style="padding:26px 16px">
    <div class="success-ico">✓</div><div style="font-size:17px;font-weight:750">支付成功 · 已接单</div>
    <div class="small muted mt8">平台正在为您匹配成都本地闲置产能</div>
    <div style="font-size:27px;font-weight:800;color:var(--red);margin-top:16px">${money(o.amount)}</div>
    <div class="divider"></div>
    <div class="kv"><span>订单号</span><b class="mono">${o.id}</b></div>
    <div class="kv"><span>交付时效</span><b class="green">${o.rush} · ${o.eta}</b></div>
    <div class="kv"><span>生产工厂</span><b>智能派单中</b></div>
    <div class="kv"><span>收货方式</span><b>${o.delivery==='pickup'?'到店自提':'快递配送'}</b></div>
    <div class="kv"><span>自提门店</span><b style="font-size:10px">${esc(o.shopName)}</b></div>
  </div></div>
  <div class="p-sec"><div class="p-card">
    <div style="font-size:12px;font-weight:700;margin-bottom:10px">接下来会发生什么</div>
    <div class="timeline">
      ${[['订单已支付','平台已收到您的模型与需求','done'],['智能派单','按工艺 / 距离 / 闲置产能匹配工厂','on'],['工厂打印生产','打印、去支撑、质检',''],['配送 / 到店',o.delivery==='pickup'?'到店凭取件码取件':'快递送达指定地址',''],['订单完成','可在订单页查看完整记录','']].map(([t,d,c])=>`<div class="tl-item ${c}"><div class="tl-t">${t}</div><div class="tl-d">${d}</div></div>`).join('')}
    </div>
  </div></div>
  <div class="row" style="padding:0 12px;gap:8px"><button class="btn" style="flex:1" onclick="setClientTab('home')">返回首页</button><button class="btn primary" style="flex:1" onclick="setClientTab('orders')">查看订单</button></div>`;
}

/* ---------- 订单页 ---------- */
function clientOrders() {
  const f = State.client.orderFilter;
  const tabs = [['all','全部'],['pending','待派单'],['producing','生产中'],['taken','待取件/配送'],['done','已完成']];
  const match = o => f==='all' ? true : f==='taken' ? ['pickup','shipping','quality'].includes(o.status) : f==='done' ? o.status==='done' : f==='producing' ? ['producing','quality'].includes(o.status) : o.status===f;
  const list = DB.orders.filter(match);
  return `<div class="tabs" style="padding:0 6px;background:#fff">${tabs.map(([k,n])=>`<button class="${f===k?'active':''}" onclick="setOrderFilter('${k}')">${n}</button>`).join('')}</div>
  ${list.length ? list.map(o=>`<div class="p-order" onclick="clientOrderDetail('${o.id}')">
    <div class="o-h"><span class="mono">${o.id}</span><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></div>
    <div class="o-b"><div class="o-img">${o.craft==='FDM'?'▤':'◈'}</div>
      <div class="o-f"><div class="o-t">${esc(o.files[0].name)}${o.files.length>1?' 等 '+o.files.length+' 件':''}</div>
      <div class="o-s">${o.craft} · ${esc(o.material)} · ${o.grams} g × ${o.qty}</div>
      <div class="o-s">${o.createdAt} · ${o.rush}</div></div>
      <div class="o-m">${money(o.amount)}</div></div>
    <div class="o-f2"><span class="small muted" style="margin-right:auto">${o.delivery==='pickup'?'到店自提':'快递配送'} · ${esc(o.shopName)}</span><button class="btn sm" onclick="event.stopPropagation();clientOrderDetail('${o.id}')">查看详情</button></div>
  </div>`).join('') : `<div class="empty"><div class="e-i">▤</div>暂无该状态订单</div>`}`;
}
function setOrderFilter(k) { State.client.orderFilter = k; render(); }
function orderTimeline(o) {
  const seq = o.delivery==='express' ? ['pending','producing','quality','shipping','done'] : ['pending','producing','quality','pickup','done'];
  const idx = seq.indexOf(o.status);
  const steps = [
    ['订单已支付 · 进入派单池', o.createdAt],
    ['平台派单 · 工厂打印中', o.factoryName || '智能派单中'],
    ['打印完成 · 质检中', '尺寸校验 / 去支撑 / 清洗'],
    [o.delivery==='express'?'快递已发出':'已到店 · 待取件', o.delivery==='express'?'顺丰速运 · 成都':'取件码 '+o.pickupCode],
    ['订单已完成', '感谢使用速立印']
  ];
  return `<div class="timeline">${steps.map((s,i)=>`<div class="tl-item ${i<idx?'done':i===idx?'on':''}"><div class="tl-t">${s[0]}</div><div class="tl-d">${s[1]}</div></div>`).join('')}</div>`;
}
function clientOrderDetail(id) {
  const o = DB.orders.find(x=>x.id===id); if (!o) return;
  showModalInfo('订单详情 · ' + o.id, `<div class="between mb12"><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span><b class="mono">${money(o.amount)}</b></div>
  <div class="divider"></div><div style="font-size:12px;font-weight:700;margin-bottom:10px">模型与工艺</div>
  <table><thead><tr><th>模型</th><th>克重</th><th>尺寸 / 体积</th></tr></thead><tbody>${o.files.map(f=>`<tr><td>${esc(f.name)} × ${o.qty}</td><td>${f.grams} g</td><td>${esc(f.dims)} / ${f.volume} cm³</td></tr>`).join('')}</tbody></table>
  <div class="small muted mt8">${o.craft} · ${esc(o.material)} · ${o.rush}${o.layer?' · '+o.layer+'mm · 填充 '+o.fill+'%':''}</div>
  <div class="divider"></div><div style="font-size:12px;font-weight:700;margin-bottom:10px">费用明细</div>
  <div class="p-detail-list">${[['材料费',o.fee.material],['起步价',o.fee.start],['后处理',o.fee.post],['加急费',o.fee.rush],['配送费',o.fee.express]].map(([a,b])=>`<div class="dl"><span>${a}</span><b>${money(b)}</b></div>`).join('')}</div>
  <div class="divider"></div><div style="font-size:12px;font-weight:700;margin-bottom:12px">订单进度</div>${orderTimeline(o)}
  <div class="divider"></div><div class="small muted">收货：${esc(o.address)}<br>来源门店：${esc(o.shopName)}　生产工厂：${esc(o.factoryName||'待派单')}<br>联系人：${esc(o.customer)} ${esc(o.phone)}${o.remark?'<br>备注：'+esc(o.remark):''}</div>`);
}

/* ---------- 我的 ---------- */
function clientMine() {
  const my = DB.orders.filter(o=>o.customer===State.client.contact || o.customerId==='C-NEW');
  const total = my.reduce((s,o)=>s+o.amount,0);
  return `<div class="p-sec"><div class="p-card" style="background:linear-gradient(120deg,#0a3ea8,#1668ff);color:#fff;border:none">
    <div class="row"><div style="width:46px;height:46px;border-radius:14px;background:rgba(255,255,255,.2);display:grid;place-items:center;font-size:20px">◉</div>
    <div><b style="font-size:14px">${esc(State.client.contact||'速立印用户')}</b><div style="font-size:10px;color:#cfe0ff;margin-top:3px">${my.length?'已下单 '+my.length+' 单 · 累计 '+money(total):'个人创客 · 成都'}</div></div></div>
  </div></div>
  <div class="p-sec"><div class="row" style="gap:8px">
    ${[['待派单',my.filter(o=>o.status==='pending').length],['生产中',my.filter(o=>['producing','quality'].includes(o.status)).length],['待取件',my.filter(o=>['pickup','shipping'].includes(o.status)).length],['已完成',my.filter(o=>o.status==='done').length]].map(([n,v])=>`<div class="p-card center" style="flex:1;margin:0;padding:12px 4px"><b style="font-size:17px;color:var(--blue)">${v}</b><div class="small muted" style="font-size:9.5px">${n}</div></div>`).join('')}
  </div></div>
  <div class="p-sec"><div class="p-sec-t">常用服务</div><div class="p-card">
    ${[['▤','我的模型库','已上传图纸云端保存 30 天'],['⌖','常用收货地址',''],['◈','电子发票',''],['◇','优惠券','新客立减 10 元'],['?','帮助与客服','9:00 - 21:00 在线']].map(([i,n,d])=>`<div class="row between" style="padding:10px 0;border-bottom:1px solid var(--line2)" onclick="toast('${n}：演示版功能入口')"><div class="row"><span style="width:24px;color:var(--blue);font-size:15px">${i}</span><b style="font-size:11.5px">${n}</b></div><span class="small muted">${d} ›</span></div>`).join('')}
  </div></div>
  <div class="p-sec"><div class="p-card small muted" style="line-height:1.8">
    <b style="color:var(--ink)">面向谁</b><br>高校学生毕业设计 / 硬件创业公司结构手板 / 个人创客原型验证 / 科研样件。<br><br>
    <b style="color:var(--ink)">服务范围</b><br>成都市全域，合作图文店 ${DB.shops.length} 家 · 联网工厂 ${DB.factories.length} 家。
  </div></div>`;
}

/* =========================================================
   二、运营后台管理平台
   ========================================================= */
const ADMIN_MENU = [
  { g:'经营', items:[['dash','▦','经营看板'],['orders','▤','订单管理'],['customers','◉','客户管理']] },
  { g:'供给', items:[['factories','⬡','工厂与产能'],['shops','⌖','图文店管理']] },
  { g:'配置', items:[['pricing','◇','价格与工艺'],['finance','¥','财务结算'],['settings','⚙','系统设置']] }
];
function renderAdmin() {
  const p = State.admin.page;
  const title = ADMIN_MENU.flatMap(g=>g.items).find(x=>x[0]===p) || ['','','经营看板'];
  const pending = DB.orders.filter(o=>o.status==='pending').length;
  return `<div class="pc-shell">
    <aside class="pc-side">
      <div class="s-brand"><div class="b-logo">速</div><div><b>速立印 运营后台</b><small>SULIYIN CONSOLE</small></div></div>
      ${ADMIN_MENU.map(g=>`<div class="s-group">${g.g}</div>${g.items.map(([k,i,n])=>`<div class="s-item ${p===k?'active':''}" onclick="setAdminPage('${k}')"><span class="ic">${i}</span>${n}${k==='orders'&&pending?`<span class="bd">${pending}</span>`:''}</div>`).join('')}`).join('')}
      <div class="s-foot">成都运营中心<br>v1.0 · 产能共享调度系统<br>数据实时同步三端</div>
    </aside>
    <div class="pc-main">
      <div class="pc-top"><div class="crumb">${title[2]}<small>运营后台 / ${title[2]}</small></div>
        <div class="t-right"><div class="t-search">⌕ <input placeholder="搜索订单 / 客户 / 单号" value="${esc(State.admin.keyword)}" oninput="State.admin.keyword=this.value;refreshAdminTable()"></div>
        <span class="tag green">● 系统正常</span><div class="avatar">运营</div></div></div>
      <div class="pc-content">${adminPage()}</div>
    </div></div>`;
}
function setAdminPage(k) { State.admin.page = k; render(); }
function refreshAdminTable() { if (State.admin.page==='orders') { const el = $('#orderTbody'); if (el) el.innerHTML = adminOrderRows(); } else if (State.admin.page==='customers') { const el=$('#cusTbody'); if(el) el.innerHTML = adminCustomerRows(); } }

function adminPage() {
  const p = State.admin.page;
  return p==='dash' ? adminDash() : p==='orders' ? adminOrders() : p==='customers' ? adminCustomers() : p==='factories' ? adminFactories() : p==='shops' ? adminShops() : p==='pricing' ? adminPricing() : p==='finance' ? adminFinance() : adminSettings();
}
function kpi(icon,label,val,foot,cls) { return `<div class="kpi"><div class="k-ico">${icon}</div><div class="k-l">${label}</div><div class="k-v ${cls||''}">${val}</div><div class="k-f">${foot}</div></div>`; }

function adminDash() {
  const orders = DB.orders;
  const todayOrders = 128 + State.sessionNewOrders;
  const todayRevenue = 18640 + State.sessionNewAmount;
  const pending = orders.filter(o=>o.status==='pending').length;
  const running = orders.filter(o=>['producing','quality'].includes(o.status)).length;
  const doneRate = 96.8;
  const craftCnt = { FDM: orders.filter(o=>o.craft==='FDM').length, SLA: orders.filter(o=>o.craft==='SLA').length };
  const labels = ['11/23','11/24','11/25','11/26','11/27','11/28','11/29'];
  const chart = lineChart(labels, [
    { data:[86,94,103,98,118,124,todayOrders], color:'#1668ff', fill:true },
    { data:[42,48,55,51,66,71,Math.round(todayRevenue/240)], color:'#00b8d4' }
  ]);
  const donutSvg = donut([{value:craftCnt.FDM||1,color:'#1668ff'},{value:craftCnt.SLA||1,color:'#7a5af8'}]);
  return `<div class="page-head"><div><h2>经营看板</h2><p>成都区域 · 三端实时数据汇总 · 更新于 ${nowStr()}</p></div><div class="row"><button class="btn" onclick="toast('报表已导出（演示）')">导出日报</button><button class="btn primary" onclick="setAdminPage('orders')">进入订单池</button></div></div>
  <div class="grid" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('▤','今日订单',todayOrders,`<b>+${12+State.sessionNewOrders}%</b> 较昨日`,'')}
    ${kpi('¥','今日营收',money(todayRevenue),`<b>+8.4%</b> 较昨日`,'')}
    ${kpi('◷','平均交付时长','8.6 h',`<b>${doneRate}%</b> 时效达成率`,'green')}
    ${kpi('⬡','闲置产能利用率','62.4%','联网设备 100+ 台','blue')}
  </div>
  <div class="grid mt16" style="grid-template-columns:1.9fr 1fr">
    <div class="card"><div class="card-h"><h3>近 7 日订单量与营收趋势</h3><div class="legend"><span><i style="background:#1668ff"></i>订单量</span><span><i style="background:#00b8d4"></i>营收(百元)</span></div></div><div class="card-b"><div class="chart-box">${chart}</div></div></div>
    <div class="card"><div class="card-h"><h3>工艺订单占比</h3></div><div class="card-b center">${donutSvg}<div class="legend" style="justify-content:center"><span><i style="background:#1668ff"></i>FDM ${craftCnt.FDM}</span><span><i style="background:#7a5af8"></i>光固化 ${craftCnt.SLA}</span></div></div></div>
  </div>
  <div class="grid mt16" style="grid-template-columns:1fr 1fr 1fr">
    <div class="card"><div class="card-h"><h3>实时订单流</h3><button class="btn sm" onclick="setAdminPage('orders')">全部 →</button></div><div class="card-b">
      ${orders.slice(0,6).map(o=>`<div class="stat-line"><div class="sl-n">${o.craft==='FDM'?'▤':'◈'}</div><div class="sl-t"><b>${esc(o.customer)}</b> · ${esc(o.files[0].name)}<div class="small muted">${esc(o.shopName)}</div></div><div style="text-align:right"><div class="strong mono">${money(o.amount)}</div><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></div></div>`).join('')}
    </div></div>
    <div class="card"><div class="card-h"><h3>待办事项</h3></div><div class="card-b">
      ${[['待派单',pending,'orange'],['生产中',running,'blue'],['待结算',DB.settlements.filter(s=>s.status==='待结算').length,'purple'],['异常订单',2,'red']].map(([n,v,c])=>`<div class="between" style="padding:11px 0;border-bottom:1px solid var(--line2)"><span class="small">${n}</span><span class="tag ${c}">${v} 条</span></div>`).join('')}
      <button class="btn primary block mt12" onclick="batchDispatch()">一键智能派单（${pending}）</button>
    </div></div>
    <div class="card"><div class="card-h"><h3>成都区域订单分布</h3></div><div class="card-b">
      ${[['武侯区',38],['高新区',31],['成华区',22],['金牛区',16],['锦江区',12],['其他',9]].map(([n,v])=>`<div style="margin-bottom:11px"><div class="between small"><span>${n}</span><b>${v}%</b></div><div class="progress mt8"><i style="width:${v*2.2}%"></i></div></div>`).join('')}
    </div></div>
  </div>
  <div class="card mt16"><div class="card-h"><h3>交付时效承诺达成</h3><span class="tag green">成都全域 · 当天 / 次日达</span></div><div class="card-b">
    <div class="grid" style="grid-template-columns:repeat(4,1fr)">
      ${[['当天达订单','42 单'],['当天达达成率','96.8%'],['次日达达成率','99.2%'],['平均生产时长','3.4 h']].map(([a,b])=>`<div class="center"><div class="small muted">${a}</div><div class="strong mt8" style="font-size:19px">${b}</div></div>`).join('')}
    </div></div></div>`;
}

/* ---------- 后台：订单管理 ---------- */
function adminOrders() {
  const a = State.admin;
  return `<div class="page-head"><div><h2>订单管理</h2><p>客户小程序 / 图文店扫码订单统一进入此派单池</p></div><div class="row"><button class="btn" onclick="toast('订单数据已导出（演示）')">导出</button><button class="btn primary" onclick="batchDispatch()">批量智能派单</button></div></div>
  <div class="card"><div class="card-h" style="flex-wrap:wrap;gap:10px">
    <div class="seg">${[['all','全部'],['pending','待派单'],['producing','生产中'],['pickup','待取件/配送'],['done','已完成']].map(([k,n])=>`<button class="${a.status===k?'active':''}" onclick="setAdminFilter('status','${k}')">${n}</button>`).join('')}</div>
    <div class="row" style="margin-left:auto">
      <select class="inp" style="width:120px" onchange="setAdminFilter('craft',this.value)"><option value="all">全部工艺</option><option value="FDM" ${a.craft==='FDM'?'selected':''}>FDM</option><option value="SLA" ${a.craft==='SLA'?'selected':''}>光固化</option></select>
      <select class="inp" style="width:170px" onchange="setAdminFilter('shop',this.value)"><option value="all">全部图文店</option>${DB.shops.map(s=>`<option value="${s.id}" ${a.shop===s.id?'selected':''}>${esc(s.name.replace('速立印 · ',''))}</option>`).join('')}</select>
    </div></div>
    <div class="tbl-wrap"><table><thead><tr><th>订单号</th><th>客户 / 类型</th><th>模型</th><th>工艺 / 材料</th><th>克重</th><th>金额</th><th>来源门店</th><th>生产工厂</th><th>状态</th><th>下单时间</th><th>操作</th></tr></thead>
    <tbody id="orderTbody">${adminOrderRows()}</tbody></table></div>
  </div>`;
}
function adminOrderRows() {
  const a = State.admin, kw = a.keyword.trim().toLowerCase();
  const list = DB.orders.filter(o => {
    if (a.status!=='all') {
      if (a.status==='pending' && o.status!=='pending') return false;
      if (a.status==='producing' && !['producing','quality'].includes(o.status)) return false;
      if (a.status==='pickup' && !['pickup','shipping'].includes(o.status)) return false;
      if (a.status==='done' && o.status!=='done') return false;
    }
    if (a.craft!=='all' && o.craft!==a.craft) return false;
    if (a.shop!=='all' && o.shopId!==a.shop) return false;
    if (kw && !(o.id+o.customer+o.files[0].name+o.shopName).toLowerCase().includes(kw)) return false;
    return true;
  });
  if (!list.length) return `<tr><td colspan="11"><div class="empty"><div class="e-i">▤</div>没有符合条件的订单</div></td></tr>`;
  return list.map(o=>`<tr>
    <td class="mono blue strong">${o.id}</td>
    <td><b>${esc(o.customer)}</b><div class="small muted">${esc(o.customerType)}</div></td>
    <td>${esc(o.files[0].name)}${o.files.length>1?` 等${o.files.length}件`:''}<div class="small muted">×${o.qty}</div></td>
    <td><span class="tag ${o.craft==='FDM'?'blue':'purple'}">${o.craft}</span><div class="small muted">${esc(o.material)}</div></td>
    <td class="mono">${o.grams} g</td>
    <td class="mono strong">${money(o.amount)}</td>
    <td>${esc(o.shopName.replace('速立印 · ',''))}</td>
    <td>${o.factoryName?esc(o.factoryName.replace(/中心|工厂|打印厂|增材/g,'')):'<span class="muted">待派单</span>'}</td>
    <td><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></td>
    <td class="small muted">${o.createdAt}</td>
    <td><div class="row" style="gap:5px"><button class="btn sm" onclick="adminOrderDetail('${o.id}')">详情</button>
      ${o.status==='pending'?`<button class="btn sm primary" onclick="dispatchOrder('${o.id}')">派单</button>`:o.status!=='done'?`<button class="btn sm" onclick="advanceOrder('${o.id}')">推进</button>`:''}</div></td>
  </tr>`).join('');
}
function setAdminFilter(k, v) { State.admin[k] = v; render(); }

function adminOrderDetail(id) {
  const o = DB.orders.find(x=>x.id===id); if (!o) return;
  openDrawer('订单详情 · ' + o.id, `<div class="between mb16"><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span><b style="font-size:20px" class="mono">${money(o.amount)}</b></div>
  <div class="grid" style="grid-template-columns:1fr 1fr;gap:10px" >
    ${[['客户',esc(o.customer)],['客户类型',esc(o.customerType)],['联系电话',esc(o.phone)],['下单时间',o.createdAt],['工艺',o.craft+' · '+esc(o.material)],['数量',o.qty+' 件 / '+o.grams+' g'],['来源门店',esc(o.shopName)],['生产工厂',esc(o.factoryName||'待派单')],['交付时效',o.rush+' · '+o.eta],['收货方式',o.delivery==='pickup'?'到店自提':'快递配送']].map(([a,b])=>`<div class="card"><div class="card-b" style="padding:10px 12px"><div class="small muted">${a}</div><div class="strong mt8" style="font-size:12px">${b}</div></div></div>`).join('')}
  </div>
  <div class="divider"></div><div style="font-size:12.5px;font-weight:700;margin-bottom:10px">模型清单</div>
  <table><thead><tr><th>文件名</th><th>克重</th><th>尺寸</th><th>体积</th></tr></thead><tbody>${o.files.map(f=>`<tr><td>${esc(f.name)}</td><td>${f.grams} g</td><td>${esc(f.dims)}</td><td>${f.volume} cm³</td></tr>`).join('')}</tbody></table>
  <div class="divider"></div><div style="font-size:12.5px;font-weight:700;margin-bottom:10px">费用构成</div>
  <div class="p-detail-list">${[['材料费',o.fee.material],['起步价',o.fee.start],['后处理',o.fee.post],['加急费',o.fee.rush],['配送费',o.fee.express]].map(([a,b])=>`<div class="dl"><span>${a}</span><b>${money(b)}</b></div>`).join('')}</div>
  <div class="divider"></div><div style="font-size:12.5px;font-weight:700;margin-bottom:12px">订单进度</div>${orderTimeline(o)}
  <div class="divider"></div><div class="small muted">收货地址：${esc(o.address)}<br>取件码：${o.pickupCode}　备注：${esc(o.remark||'无')}${o.postNames&&o.postNames.length?'<br>后处理：'+esc(o.postNames.join('、')):''}</div>`,
  `<button class="btn" onclick="closeModal()">关闭</button>
   ${o.status==='pending'?`<button class="btn primary" onclick="closeModal();dispatchOrder('${o.id}')">派单至工厂</button>`:o.status!=='done'?`<button class="btn primary" onclick="closeModal();advanceOrder('${o.id}')">推进订单状态</button>`:''}`);
}
function bestFactory(o) {
  const pool = DB.factories.filter(f=>f.crafts.includes(o.craft) && f.status==='接单中');
  return pool.sort((a,b)=>b.idle-a.idle)[0] || DB.factories[0];
}
function dispatchOrder(id) {
  const o = DB.orders.find(x=>x.id===id); if (!o || o.status!=='pending') return toast('该订单无需派单', false);
  const f = bestFactory(o);
  o.factoryId=f.id; o.factoryName=f.name; o.status='producing'; f.today++; f.idle=Math.max(10,f.idle-3);
  render(); toast(`已派单 → ${f.name}（闲置率 ${f.idle}%）`);
}
function batchDispatch() {
  const list = DB.orders.filter(o=>o.status==='pending');
  if (!list.length) return toast('当前没有待派单订单', false);
  list.forEach(o=>{ const f=bestFactory(o); o.factoryId=f.id; o.factoryName=f.name; o.status='producing'; f.today++; });
  render(); toast(`已智能派单 ${list.length} 单，按工艺 + 闲置产能 + 距离匹配`);
}
function advanceOrder(id) {
  const o = DB.orders.find(x=>x.id===id); if (!o || o.status==='done') return;
  const seq = o.delivery==='express' ? ['pending','producing','quality','shipping','done'] : ['pending','producing','quality','pickup','done'];
  const i = seq.indexOf(o.status);
  o.status = seq[Math.min(i+1,seq.length-1)];
  render(); toast(`订单 ${o.id} → ${ST[o.status].name}`);
}

/* ---------- 后台：客户管理 ---------- */
function adminCustomers() {
  return `<div class="page-head"><div><h2>客户管理</h2><p>高校学生 / 硬件创业公司 / 个人创客 / 设计服务商画像与消费记录</p></div><button class="btn" onclick="toast('客户名单已导出（演示）')">导出客户名单</button></div>
  <div class="grid mb16" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('◉','累计客户',(1286+State.sessionNewOrders).toLocaleString(),'本月新增 186 人')}
    ${kpi('▤','复购率','41.2%','较上月 +3.6%')}
    ${kpi('¥','客单价',money(146.8),'含加急与后处理')}
    ${kpi('⌖','到店扫码占比','68.4%','图文店为主要获客入口')}
  </div>
  <div class="card"><div class="card-h"><h3>客户列表</h3><span class="small muted">共 ${DB.customers.length} 位重点客户</span></div>
  <div class="tbl-wrap"><table><thead><tr><th>客户</th><th>类型</th><th>所属 / 学校</th><th>注册渠道</th><th>订单数</th><th>累计消费</th><th>常用工艺</th><th>最近下单</th><th>操作</th></tr></thead><tbody id="cusTbody">${adminCustomerRows()}</tbody></table></div></div>`;
}
function adminCustomerRows() {
  const kw = State.admin.keyword.trim().toLowerCase();
  const list = DB.customers.filter(c=>!kw || (c.name+c.type+c.school).toLowerCase().includes(kw));
  if (!list.length) return `<tr><td colspan="9"><div class="empty">无匹配客户</div></td></tr>`;
  return list.map(c=>`<tr><td><b>${esc(c.name)}</b><div class="small muted mono">${c.id}</div></td>
    <td><span class="tag ${c.type==='高校学生'?'blue':c.type==='硬件创业公司'?'purple':c.type==='个人创客'?'cyan':'orange'}">${esc(c.type)}</span></td>
    <td>${esc(c.school)}</td><td class="small">${esc(c.channel)}</td><td class="mono">${c.orders}</td><td class="mono strong">${money(c.spend)}</td>
    <td><span class="tag gray">${c.craft}</span></td><td class="small muted">${c.last}</td>
    <td><button class="btn sm" onclick="customerDetail('${c.id}')">画像</button></td></tr>`).join('');
}
function customerDetail(id) {
  const c = DB.customers.find(x=>x.id===id); if(!c) return;
  const his = DB.orders.filter(o=>o.customer===c.name);
  openDrawer('客户画像 · ' + esc(c.name), `<div class="grid" style="grid-template-columns:1fr 1fr;gap:10px">
    ${[['客户类型',esc(c.type)],['所属 / 学校',esc(c.school)],['获客渠道',esc(c.channel)],['所在城市',c.city],['累计订单',c.orders+' 单'],['累计消费',money(c.spend)],['常用工艺',c.craft],['最近下单',c.last]].map(([a,b])=>`<div class="card"><div class="card-b" style="padding:10px 12px"><div class="small muted">${a}</div><div class="strong mt8" style="font-size:12px">${b}</div></div></div>`).join('')}</div>
    <div class="divider"></div><div style="font-size:12.5px;font-weight:700;margin-bottom:10px">近期订单记录</div>
    ${his.length?his.slice(0,8).map(o=>`<div class="stat-line"><div class="sl-n">${o.craft==='FDM'?'▤':'◈'}</div><div class="sl-t"><b class="mono">${o.id}</b><div class="small muted">${esc(o.files[0].name)} · ${o.craft}</div></div><div style="text-align:right"><div class="strong mono">${money(o.amount)}</div><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></div></div>`).join(''):'<div class="empty small">暂无关联订单</div>'}
    <div class="divider"></div><div class="small muted">标签：价格敏感 · 复购潜力高 · 偏好 FDM 结构件 · 高校场景</div>`,
    `<button class="btn" onclick="closeModal()">关闭</button><button class="btn primary" onclick="toast('已创建跟进任务（演示）')">创建跟进</button>`);
}

/* ---------- 后台：工厂与产能 ---------- */
function adminFactories() {
  const totalF = DB.factories.reduce((s,f)=>s+f.fdm,0), totalS = DB.factories.reduce((s,f)=>s+f.sla,0);
  return `<div class="page-head"><div><h2>工厂与产能</h2><p>把成都周边闲置 3D 打印机联网，按工艺与闲置率智能派单</p></div><div class="row"><button class="btn" onclick="toast('产能报表已导出（演示）')">产能报表</button><button class="btn primary" onclick="toast('入驻申请链接已复制（演示）')">+ 邀请工厂入驻</button></div></div>
  <div class="grid mb16" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('⬡','联网工厂',DB.factories.length+' 家','成都本地 · 已验厂')}
    ${kpi('▤','FDM 设备',totalF+' 台','熔融沉积')}
    ${kpi('◈','光固化设备',totalS+' 台','SLA / DLP')}
    ${kpi('◷','平均闲置率','67.2%','可被调度的空余产能')}
  </div>
  <div class="grid" style="grid-template-columns:repeat(2,1fr)">
  ${DB.factories.map(f=>`<div class="card"><div class="card-h"><h3>${esc(f.name)}</h3><span class="tag ${f.status==='接单中'?'green':'gray'}">${f.status}</span></div><div class="card-b">
    <div class="row between mb12"><span class="small muted">${f.area} · ${f.id} · 评分 <b class="orange">${f.score}</b></span><span class="small">今日接单 <b class="blue">${f.today}</b> 单</span></div>
    <div class="grid" style="grid-template-columns:1fr 1fr 1fr;gap:8px">
      ${[['FDM 台数',f.fdm],['光固化台数',f.sla],['支持工艺',f.crafts.join('/')]].map(([a,b])=>`<div class="center" style="background:var(--blue-ll);border-radius:10px;padding:10px"><div class="small muted">${a}</div><div class="strong mt8">${b}</div></div>`).join('')}
    </div>
    <div class="between mt16 small"><span>当前闲置产能</span><b class="green">${f.idle}%</b></div>
    <div class="progress g mt8"><i style="width:${f.idle}%"></i></div>
    <div class="row mt16" style="gap:8px"><button class="btn sm" onclick="toast('已查看 ${esc(f.name)} 设备明细')">设备明细</button><button class="btn sm primary" onclick="toast('已向该工厂发起派单偏好设置')">派单偏好</button></div>
  </div></div>`).join('')}
  </div>
  <div class="card mt16"><div class="card-h"><h3>智能派单规则</h3><span class="tag blue">${cfg().autoDispatch?'自动派单已开启':'手动派单'}</span></div><div class="card-b">
    <div class="grid" style="grid-template-columns:repeat(4,1fr)">
      ${[['① 工艺匹配','FDM 单派给 FDM 产线，光固化单派给树脂产线'],['② 产能优先','优先选择闲置率最高的工厂，削峰填谷'],['③ 距离就近','同城按区就近，缩短物流时间'],['④ 时效兜底','当天达订单锁定 2 小时内可开机工厂']].map(([a,b])=>`<div class="card"><div class="card-b"><b style="font-size:12px">${a}</b><div class="small muted mt8" style="line-height:1.7">${b}</div></div></div>`).join('')}
    </div>
    <label class="chk mt16"><input type="checkbox" ${cfg().autoDispatch?'checked':''} onchange="cfg().autoDispatch=this.checked;render()"> 新订单自动派单（关闭后进入人工派单池）</label>
  </div></div>`;
}

/* ---------- 后台：图文店 ---------- */
function adminShops() {
  return `<div class="page-head"><div><h2>图文店管理</h2><p>传统图文店是线下接单窗口：一店一码，客户扫码下单，门店赚分润</p></div><button class="btn primary" onclick="addShopModal()">+ 新增合作门店</button></div>
  <div class="grid mb16" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('⌖','合作门店',DB.shops.length+' 家','成都 6 个主城区')}
    ${kpi('▤','本月接单',DB.shops.reduce((s,x)=>s+x.orders,0)+' 单','扫码 + 小程序自然流量')}
    ${kpi('¥','门店分润',money(DB.shops.reduce((s,x)=>s+x.month,0)),'按订单金额 '+Math.round(cfg().share.shop*100)+'% 结算')}
    ${kpi('◉','活跃门店',DB.shops.filter(s=>s.status==='营业中').length+' 家','今日有接单')}
  </div>
  <div class="card"><div class="card-h"><h3>门店列表</h3><span class="small muted">接单码由平台统一生成，绑定门店 ID</span></div>
  <div class="tbl-wrap"><table><thead><tr><th>门店</th><th>区域</th><th>店主</th><th>联系电话</th><th>地址</th><th>累计接单</th><th>本月分润</th><th>接单码</th><th>状态</th><th>操作</th></tr></thead><tbody>
  ${DB.shops.map(s=>`<tr><td><b>${esc(s.name)}</b><div class="small muted mono">${s.id} · ${s.since} 入驻</div></td><td>${s.area}</td><td>${esc(s.owner)}</td><td class="small">${s.phone}</td><td class="small">${esc(s.addr)}</td><td class="mono">${s.orders}</td><td class="mono strong">${money(s.month)}</td><td class="mono">${s.code}</td><td><span class="tag ${s.status==='营业中'?'green':'gray'}">${s.status}</span></td>
  <td><div class="row" style="gap:5px"><button class="btn sm" onclick="showShopQR('${s.id}')">接单码</button><button class="btn sm" onclick="openShopFromAdmin('${s.id}')">进入店铺端</button></div></td></tr>`).join('')}
  </tbody></table></div></div>`;
}
function showShopQR(id) {
  const s = shopById(id);
  openModal('门店专属接单码 · ' + esc(s.name), `<div class="center"><div class="qr-wrap" style="display:inline-block"><canvas data-qr="${s.id}-${s.code}"></canvas><div class="qr-cap">客户扫码 → 上传模型 → 即时报价 → 下单<br>订单自动归属 <b>${esc(s.name)}</b>（${s.id}）</div></div>
  <div class="small muted mt16">正式版使用微信小程序码，一店一码，支持海报 / 桌牌 / 门店贴纸。此处为视觉示意。</div></div>`, `<button class="btn" onclick="toast('海报已生成（演示）')">下载海报</button><button class="btn primary" onclick="closeModal()">关闭</button>`);
  hydrate();
}
function openShopFromAdmin(id) { State.shop.shopId=id; State.shop.page='dash'; setView('shop'); toast('已切换到该门店的图文店平台视角'); }
function addShopModal() {
  openModal('新增合作图文店', `<div class="grid" style="grid-template-columns:1fr 1fr">
    <div class="field"><label class="fld">门店名称</label><input class="inp" id="nsName" placeholder="如：速立印 · 天府五街店"></div>
    <div class="field"><label class="fld">所在区域</label><select class="inp" id="nsArea">${['武侯区','高新区','成华区','金牛区','锦江区','龙泉驿区','青羊区','温江区'].map(x=>`<option>${x}</option>`).join('')}</select></div>
    <div class="field"><label class="fld">店主姓名</label><input class="inp" id="nsOwner"></div>
    <div class="field"><label class="fld">联系电话</label><input class="inp" id="nsPhone"></div>
    <div class="field" style="grid-column:1/3"><label class="fld">门店地址</label><input class="inp" id="nsAddr"></div>
  </div>`, `<button class="btn" onclick="closeModal()">取消</button><button class="btn primary" onclick="saveShop()">创建并生成接单码</button>`);
}
function saveShop() {
  const name = $('#nsName').value.trim(); if (!name) return toast('请填写门店名称', false);
  const id = 'S' + pad(DB.shops.length+1);
  DB.shops.push({ id, name, area:$('#nsArea').value, owner:$('#nsOwner').value||'待补充', phone:$('#nsPhone').value||'待补充', addr:$('#nsAddr').value||'待补充', orders:0, month:0, status:'营业中', code:String(Math.floor(rand(100000,999999))), since:'2026-11' });
  closeModal(); render(); toast('门店已创建，接单码已生成');
}

/* ---------- 后台：价格与工艺（联动客户端） ---------- */
function adminPricing() {
  const c = cfg();
  return `<div class="page-head"><div><h2>价格与工艺配置</h2><p>此处修改后，客户小程序即时报价与图文店端价格实时同步生效</p></div><button class="btn primary" onclick="savePricing()">保存并同步到三端</button></div>
  <div class="grid" style="grid-template-columns:1fr 1fr">
    <div class="card"><div class="card-h"><h3>基础计价</h3><span class="tag blue">核心单价</span></div><div class="card-b">
      <div class="field"><label class="fld">FDM 工艺单价（元 / 克）</label><input class="inp mono" id="pcFDM" type="number" step="0.01" value="${c.priceFDM}"></div>
      <div class="field"><label class="fld">光固化工艺单价（元 / 克）</label><input class="inp mono" id="pcSLA" type="number" step="0.01" value="${c.priceSLA}"></div>
      <div class="field"><label class="fld">单件起步价 / 开机费（元）</label><input class="inp mono" id="pcStart" type="number" step="0.5" value="${c.startFee}"></div>
      <div class="field"><label class="fld">当天达加急费（元）</label><input class="inp mono" id="pcRush" type="number" step="1" value="${c.rush['当天达']}"></div>
      <div class="field" style="margin-bottom:0"><label class="fld">快递配送费（元）</label><input class="inp mono" id="pcExpress" type="number" step="1" value="${c.express.express}"></div>
    </div></div>
    <div class="card"><div class="card-h"><h3>分润比例</h3><span class="tag green">合计 100%</span></div><div class="card-b">
      ${[['shop','图文店分润'],['platform','平台服务费'],['factory','工厂生产款']].map(([k,n])=>`<div class="field"><label class="fld">${n}（%）</label><input class="inp mono" id="sh_${k}" type="number" step="1" value="${(c.share[k]*100).toFixed(0)}"></div>`).join('')}
      <div class="small muted">订单实付金额按此比例自动拆分，分别进入图文店、平台与工厂的结算账户。</div>
      <div class="divider"></div><div class="small muted">当前会话客户端报价示例：<b class="blue">${money(curQuote().total)}</b>（${State.client.files.length} 个模型）</div>
    </div></div>
  </div>
  <div class="card mt16"><div class="card-h"><h3>后处理加价项</h3></div><div class="card-b"><div class="tbl-wrap"><table><thead><tr><th>项目</th><th>计价单位</th><th>加价（元）</th></tr></thead><tbody>
    ${c.post.map((p,i)=>`<tr><td><b>${p.name}</b></td><td>${p.unit}</td><td><input class="inp mono" style="width:110px" id="pp_${i}" type="number" step="1" value="${p.price}"></td></tr>`).join('')}
  </tbody></table></div></div></div>
  <div class="card mt16"><div class="card-h"><h3>材料密度与系数</h3></div><div class="card-b"><div class="tbl-wrap"><table><thead><tr><th>材料</th><th>密度 g/cm³</th><th>价格系数</th><th>适用工艺</th></tr></thead><tbody>
    ${Object.keys(c.density).map(m=>`<tr><td><b>${m}</b></td><td class="mono">${c.density[m]}</td><td class="mono">× ${c.materialFactor[m]}</td><td><span class="tag ${['PLA','PLA+','ABS','PETG','TPU'].includes(m)?'blue':'purple'}">${['PLA','PLA+','ABS','PETG','TPU'].includes(m)?'FDM':'光固化'}</span></td></tr>`).join('')}
  </tbody></table></div></div></div>`;
}
function savePricing() {
  const c = cfg();
  c.priceFDM = +$('#pcFDM').value || c.priceFDM;
  c.priceSLA = +$('#pcSLA').value || c.priceSLA;
  c.startFee = +$('#pcStart').value || c.startFee;
  c.rush['当天达'] = +$('#pcRush').value || 0;
  c.express.express = +$('#pcExpress').value || 0;
  c.share.shop = (+$('#sh_shop').value||0)/100;
  c.share.platform = (+$('#sh_platform').value||0)/100;
  c.share.factory = (+$('#sh_factory').value||0)/100;
  c.post.forEach((p,i)=>{ p.price = +$('#pp_'+i).value || 0; });
  render(); toast('价格已保存，客户端与图文店端报价已实时同步');
}

/* ---------- 后台：财务结算 ---------- */
function adminFinance() {
  const s = DB.settlements;
  const wait = s.filter(x=>x.status==='待结算').reduce((a,b)=>a+b.amount,0);
  const done = s.filter(x=>x.status==='已结算').reduce((a,b)=>a+b.amount,0);
  return `<div class="page-head"><div><h2>财务结算</h2><p>平台服务费、图文店分润、工厂生产款自动拆账与对账</p></div><button class="btn primary" onclick="genSettlement()">生成周结算单</button></div>
  <div class="grid mb16" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('¥','本月交易额',money(128640+State.sessionNewAmount),'实付口径')}
    ${kpi('◈','平台服务费',money((128640+State.sessionNewAmount)*cfg().share.platform),Math.round(cfg().share.platform*100)+'% 抽成')}
    ${kpi('⌖','待结算',money(wait),s.filter(x=>x.status==='待结算').length+' 笔待打款')}
    ${kpi('✓','已结算',money(done),'本周已完成')}
  </div>
  <div class="card"><div class="card-h"><h3>结算单</h3><span class="small muted">T+7 周结 · 自动对账</span></div>
  <div class="tbl-wrap"><table><thead><tr><th>结算单号</th><th>结算对象</th><th>类型</th><th>账期</th><th>金额</th><th>状态</th><th>操作</th></tr></thead><tbody>
  ${s.map(x=>`<tr><td class="mono blue">${x.id}</td><td><b>${esc(x.target)}</b></td><td><span class="tag ${x.type==='图文店分润'?'cyan':'purple'}">${x.type}</span></td><td>${x.period}</td><td class="mono strong">${money(x.amount)}</td><td><span class="tag ${x.status==='已结算'?'green':'orange'}">${x.status}</span></td><td>${x.status==='待结算'?`<button class="btn sm primary" onclick="paySettlement('${x.id}')">确认打款</button>`:`<button class="btn sm" onclick="toast('回单已下载（演示）')">回单</button>`}</td></tr>`).join('')}
  </tbody></table></div></div>`;
}
function paySettlement(id) { const x=DB.settlements.find(s=>s.id===id); if(x){x.status='已结算';render();toast('已确认打款：'+esc(x.target));} }
function genSettlement() {
  const s = shopById(State.shop.shopId);
  DB.settlements.unshift({ id:'JS'+Date.now().toString().slice(-10), target:s.name, type:'图文店分润', period:'11/29 - 12/05', amount:+(DB.orders.filter(o=>o.shopId===s.id).reduce((a,b)=>a+b.amount,0)*cfg().share.shop).toFixed(2), status:'待结算' });
  render(); toast('周结算单已生成');
}

/* ---------- 后台：系统设置 ---------- */
function adminSettings() {
  const c = cfg();
  return `<div class="page-head"><div><h2>系统设置</h2><p>业务参数、上传限制与三端角色说明</p></div></div>
  <div class="grid" style="grid-template-columns:1fr 1fr">
    <div class="card"><div class="card-h"><h3>业务参数</h3></div><div class="card-b">
      ${[['运营城市','成都市'],['交付承诺','当天达 / 次日达'],['单次上传上限',c.maxFiles+' 个文件'],['单文件大小上限',c.maxSizeMB+' MB'],['支持格式',c.formats.join(' / ')],['自动派单',c.autoDispatch?'已开启':'已关闭']].map(([a,b])=>`<div class="kv"><span>${a}</span><b>${b}</b></div>`).join('')}
    </div></div>
    <div class="card"><div class="card-h"><h3>三端角色与数据流</h3></div><div class="card-b">
      ${[['① 客户小程序','上传模型 / 即时报价 / 下单支付 / 订单追踪'],['② 运营后台','客户与订单 / 派单调度 / 产能 / 价格 / 结算'],['③ 图文店平台','一店一码 / 本店接单 / 取件核销 / 分润']].map(([a,b])=>`<div class="stat-line"><div class="sl-n">✓</div><div class="sl-t"><b>${a}</b><div class="small muted">${b}</div></div></div>`).join('')}
      <div class="divider"></div><div class="small muted">订单状态在三个端之间实时同步：待派单 → 生产中 → 质检中 → 待取件 / 配送中 → 已完成。</div>
    </div></div>
  </div>
  <div class="card mt16"><div class="card-h"><h3>工程化落地清单</h3><span class="tag blue">原型 → 上线</span></div><div class="card-b">
    <div class="grid" style="grid-template-columns:repeat(3,1fr)">
      ${[['客户端','微信小程序原生工程 / 微信登录 / 微信支付 / 文件直传对象存储 / WebGL 模型预览'],['服务端','订单与派单服务 / STEP·3MF 切片核价引擎 / 工厂接单 API / 物流面单 / 消息推送'],['管理端','RBAC 权限 / 数据看板 / 对账导出 / 门店与工厂入驻审核 / 小程序码批量生成']].map(([a,b])=>`<div class="card"><div class="card-b"><span class="tag blue">${a}</span><div class="small muted mt8" style="line-height:1.8">${b}</div></div></div>`).join('')}
    </div></div></div>`;
}

/* =========================================================
   三、图文打印店管理平台
   ========================================================= */
const SHOP_MENU = [['dash','▦','接单看板'],['orders','▤','本店订单'],['qrcode','⌗','我的接单码'],['finance','¥','结算收益'],['notice','◇','消息通知'],['settings','⚙','店铺设置']];
function renderShop() {
  const s = shopById(State.shop.shopId), p = State.shop.page;
  const title = SHOP_MENU.find(x=>x[0]===p)[2];
  const pending = DB.orders.filter(o=>o.shopId===s.id && o.status==='pending').length;
  return `<div class="pc-shell">
    <aside class="pc-side">
      <div class="s-brand"><div class="b-logo" style="background:linear-gradient(135deg,#00b8d4,#1668ff)">店</div><div><b>速立印 门店端</b><small>SHOP CONSOLE</small></div></div>
      <div class="s-group">门店工作台</div>
      ${SHOP_MENU.map(([k,i,n])=>`<div class="s-item ${p===k?'active':''}" onclick="setShopPage('${k}')"><span class="ic">${i}</span>${n}${k==='orders'&&pending?`<span class="bd">${pending}</span>`:''}</div>`).join('')}
      <div class="s-foot">${esc(s.name)}<br>${s.area} · ${s.id}<br>店主 ${esc(s.owner)}</div>
    </aside>
    <div class="pc-main">
      <div class="pc-top"><div class="crumb">${title}<small>当前门店：${esc(s.name)}</small></div>
        <div class="t-right"><select class="inp" style="width:200px" onchange="switchShop(this.value)">${DB.shops.map(x=>`<option value="${x.id}" ${x.id===s.id?'selected':''}>${esc(x.name)}</option>`).join('')}</select>
        <span class="tag ${s.status==='营业中'?'green':'gray'}">${s.status}</span><div class="avatar" style="background:#e2f9fd;color:#07869c">店</div></div></div>
      <div class="pc-content">${shopPage()}</div>
    </div></div>`;
}
function setShopPage(k) { State.shop.page=k; render(); }
function switchShop(id) { State.shop.shopId=id; render(); toast('已切换门店视角'); }
function shopOrders() { const s = shopById(State.shop.shopId); return DB.orders.filter(o=>o.shopId===s.id); }
function shopPage() {
  const p = State.shop.page;
  return p==='dash' ? shopDash() : p==='orders' ? shopOrdersPage() : p==='qrcode' ? shopQRPage() : p==='finance' ? shopFinance() : p==='notice' ? shopNotice() : shopSettings();
}
function shopDash() {
  const s = shopById(State.shop.shopId), list = shopOrders();
  const today = 18 + State.sessionNewOrders;
  const profit = 286 + State.sessionNewAmount*cfg().share.shop;
  return `<div class="page-head"><div><h2>接单看板</h2><p>${esc(s.name)} · ${s.area} · 数据与客户小程序 / 运营后台实时同步</p></div><button class="btn primary" onclick="setShopPage('qrcode')">展示接单码</button></div>
  <div class="grid" style="grid-template-columns:repeat(5,1fr)">
    ${kpi('⌗','今日扫码','34','客户到店扫码次数')}
    ${kpi('▤','今日下单',today+' 单','含小程序自然流量')}
    ${kpi('⬡','生产中',list.filter(o=>['producing','quality'].includes(o.status)).length+' 单','工厂正在打印')}
    ${kpi('◈','待取件',list.filter(o=>o.status==='pickup').length+' 单','客户到店凭码取件')}
    ${kpi('¥','今日预估分润',money(profit),'按 '+Math.round(cfg().share.shop*100)+'% 分润')}
  </div>
  <div class="grid mt16" style="grid-template-columns:1fr 1.6fr">
    <div class="card"><div class="card-h"><h3>专属接单码</h3><span class="tag green">营业中</span></div><div class="card-b center">
      <canvas data-qr="${s.id}-${s.code}" style="max-width:100%"></canvas>
      <div class="small muted mt12">打印张贴在收银台 / 门口，客户扫码即可上传模型下单<br>订单自动归属本店，取件也回到本店</div>
      <button class="btn primary mt12" onclick="setShopPage('qrcode')">下载 / 生成海报</button>
    </div></div>
    <div class="card"><div class="card-h"><h3>本店最近订单</h3><button class="btn sm" onclick="setShopPage('orders')">全部 →</button></div><div class="card-b">
      ${list.slice(0,7).map(o=>`<div class="stat-line"><div class="sl-n">${o.craft==='FDM'?'▤':'◈'}</div><div class="sl-t"><b>${esc(o.customer)}</b> · ${esc(o.files[0].name)}<div class="small muted mono">${o.id} · ${o.createdAt}</div></div><div style="text-align:right"><div class="strong mono">${money(o.amount)}</div><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></div></div>`).join('') || '<div class="empty">暂无订单</div>'}
    </div></div>
  </div>
  <div class="card mt16"><div class="card-h"><h3>门店经营提示</h3></div><div class="card-b">
    <div class="grid" style="grid-template-columns:repeat(3,1fr)">
      ${[['不需要买设备','零投入接入 3D 打印接单，平台调度成都闲置工厂产能'],['交付快是卖点','当天 / 次日交付，学生毕设、创业打样最看重时效'],['分润自动到账','订单实付按 '+Math.round(cfg().share.shop*100)+'% 计入门店，T+7 周结']].map(([a,b])=>`<div class="card"><div class="card-b"><b style="font-size:12px">${a}</b><div class="small muted mt8" style="line-height:1.7">${b}</div></div></div>`).join('')}
    </div></div></div>`;
}
function shopOrdersPage() {
  const s = shopById(State.shop.shopId), f = State.shop.status;
  const list = shopOrders().filter(o=>f==='all'?true:f==='todo'?['pending','producing','quality'].includes(o.status):f==='pickup'?o.status==='pickup':o.status==='done');
  return `<div class="page-head"><div><h2>本店订单</h2><p>客户扫码下单后自动归属本店，可核销取件、查看生产进度</p></div></div>
  <div class="card"><div class="card-h"><div class="seg">${[['all','全部'],['todo','生产中'],['pickup','待取件'],['done','已完成']].map(([k,n])=>`<button class="${f===k?'active':''}" onclick="State.shop.status='${k}';render()">${n}</button>`).join('')}</div><span class="small muted">共 ${list.length} 单</span></div>
  <div class="tbl-wrap"><table><thead><tr><th>订单号</th><th>客户</th><th>模型</th><th>工艺</th><th>金额</th><th>预计交付</th><th>取件码</th><th>状态</th><th>操作</th></tr></thead><tbody>
  ${list.length?list.map(o=>`<tr><td class="mono blue strong">${o.id}</td><td>${esc(o.customer)}<div class="small muted">${esc(o.phone)}</div></td><td>${esc(o.files[0].name)} × ${o.qty}</td><td><span class="tag ${o.craft==='FDM'?'blue':'purple'}">${o.craft}</span></td><td class="mono strong">${money(o.amount)}</td><td class="small">${o.eta}</td><td class="mono">${o.pickupCode}</td><td><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span></td>
  <td><div class="row" style="gap:5px"><button class="btn sm" onclick="shopOrderDetail('${o.id}')">详情</button>${o.status==='pickup'?`<button class="btn sm primary" onclick="verifyPickup('${o.id}')">核销取件</button>`:''}</div></td></tr>`).join(''):`<tr><td colspan="9"><div class="empty"><div class="e-i">▤</div>暂无该状态订单</div></td></tr>`}
  </tbody></table></div></div>`;
}
function shopOrderDetail(id) {
  const o = DB.orders.find(x=>x.id===id); if(!o) return;
  openDrawer('订单详情 · ' + o.id, `<div class="between mb16"><span class="tag ${ST[o.status].cls}">${ST[o.status].name}</span><b style="font-size:20px" class="mono">${money(o.amount)}</b></div>
  ${[['客户',esc(o.customer)],['联系电话',esc(o.phone)],['模型',esc(o.files[0].name)+' × '+o.qty],['工艺',o.craft+' · '+esc(o.material)],['克重',o.grams+' g'],['交付时效',o.rush+' · '+o.eta],['收货方式',o.delivery==='pickup'?'到店自提':'快递配送'],['取件码',o.pickupCode],['生产工厂',esc(o.factoryName||'待派单')]].map(([a,b])=>`<div class="kv"><span>${a}</span><b>${b}</b></div>`).join('')}
  <div class="divider"></div><div style="font-size:12.5px;font-weight:700;margin-bottom:12px">生产与配送进度</div>${orderTimeline(o)}
  <div class="divider"></div><div class="small muted">收货：${esc(o.address)}${o.remark?'<br>备注：'+esc(o.remark):''}</div>`,
  `<button class="btn" onclick="closeModal()">关闭</button>${o.status==='pickup'?`<button class="btn primary" onclick="closeModal();verifyPickup('${o.id}')">核销取件</button>`:''}`);
}
function verifyPickup(id) {
  const o = DB.orders.find(x=>x.id===id); if(!o) return;
  o.status='done'; render();
  openModal('取件核销成功', `<div class="center"><div class="success-ico">✓</div><div style="font-size:15px;font-weight:700">客户已取件，订单完成</div>
  <div class="small muted mt8">取件码 ${o.pickupCode} 已核销 · ${esc(o.shopName)}</div>
  <div class="divider"></div><div class="kv"><span>订单金额</span><b>${money(o.amount)}</b></div><div class="kv"><span>本店分润（${Math.round(cfg().share.shop*100)}%）</span><b class="green">${money(o.amount*cfg().share.shop)}</b></div></div>`,
  `<button class="btn primary" onclick="closeModal()">完成</button>`);
}
function shopQRPage() {
  const s = shopById(State.shop.shopId);
  return `<div class="page-head"><div><h2>我的接单码</h2><p>一店一码，客户扫码后订单自动归属 ${esc(s.name)}</p></div></div>
  <div class="grid" style="grid-template-columns:1fr 1fr">
    <div class="card"><div class="card-h"><h3>门店小程序码</h3><span class="tag blue">${s.id}</span></div><div class="card-b center">
      <div class="qr-wrap" style="display:inline-block"><canvas data-qr="${s.id}-${s.code}"></canvas>
      <div class="qr-cap"><b style="font-size:13px;color:var(--ink)">${esc(s.name)}</b><br>扫码上传 3D 模型 · 一键报价 · 到店取件<br>成都市 ${s.area} · 当天 / 次日交付</div></div>
      <div class="row mt16" style="justify-content:center;gap:8px"><button class="btn" onclick="toast('二维码图片已下载（演示）')">下载图片</button><button class="btn" onclick="toast('桌牌海报已生成（演示）')">生成桌牌</button><button class="btn primary" onclick="toast('已发送至门店打印机（演示）')">打印张贴</button></div>
    </div></div>
    <div class="card"><div class="card-h"><h3>使用说明</h3></div><div class="card-b">
      <div class="timeline">
        ${[['布置接单码','打印后放收银台、门口或打印区'],['客户扫码上传','学生 / 创客到店扫码，上传 3D 图纸'],['即时报价下单','小程序自动算价，客户在线支付'],['工厂生产','平台派单至成都联网工厂'],['回到本店取件','快递送到店或客户指定地址，凭取件码核销'],['分润到账','按订单金额 '+Math.round(cfg().share.shop*100)+'% 计入门店账户，T+7 周结']].map(([a,b],i)=>`<div class="tl-item ${i<2?'done':i===2?'on':''}"><div class="tl-t">${a}</div><div class="tl-d">${b}</div></div>`).join('')}
      </div>
      <div class="divider"></div>
      <div class="small muted">正式版由微信小程序后台生成带门店参数的「小程序码」，可统计各店扫码量、转化率与来源，支持批量生成与作废。</div>
      <div class="divider"></div>
      <div class="kv"><span>门店编号</span><b class="mono">${s.id}</b></div><div class="kv"><span>核销码</span><b class="mono">${s.code}</b></div><div class="kv"><span>累计接单</span><b>${s.orders} 单</b></div>
    </div></div>
  </div>`;
}
function shopFinance() {
  const s = shopById(State.shop.shopId), list = shopOrders();
  const total = list.reduce((a,b)=>a+b.amount,0)*cfg().share.shop;
  return `<div class="page-head"><div><h2>结算收益</h2><p>零设备投入，按订单金额分润；平台 T+7 周结自动打款</p></div><button class="btn primary" onclick="toast('提现申请已提交（演示）')">申请提现</button></div>
  <div class="grid mb16" style="grid-template-columns:repeat(4,1fr)">
    ${kpi('¥','本月已结分润',money(s.month),'已到账')}
    ${kpi('◷','待结算',money(total),'本周订单累计')}
    ${kpi('▤','本月订单',list.length+' 单','扫码 + 自然流量')}
    ${kpi('◈','分润比例',Math.round(cfg().share.shop*100)+'%','由平台统一配置')}
  </div>
  <div class="card"><div class="card-h"><h3>分润明细</h3><span class="small muted">每笔订单自动拆账</span></div>
  <div class="tbl-wrap"><table><thead><tr><th>订单号</th><th>下单时间</th><th>客户</th><th>订单金额</th><th>分润比例</th><th>本店分润</th><th>状态</th></tr></thead><tbody>
  ${list.map(o=>`<tr><td class="mono blue">${o.id}</td><td class="small muted">${o.createdAt}</td><td>${esc(o.customer)}</td><td class="mono">${money(o.amount)}</td><td>${Math.round(cfg().share.shop*100)}%</td><td class="mono strong green">${money(o.amount*cfg().share.shop)}</td><td><span class="tag ${o.status==='done'?'green':'orange'}">${o.status==='done'?'已结算':'待结算'}</span></td></tr>`).join('')}
  </tbody></table></div></div>`;
}
function shopNotice() {
  const s = shopById(State.shop.shopId), list = shopOrders().slice(0,6);
  return `<div class="page-head"><div><h2>消息通知</h2><p>新订单、工厂发货、取件提醒实时推送</p></div><button class="btn" onclick="toast('已全部标记为已读')">全部标为已读</button></div>
  <div class="card"><div class="card-b">
  ${[['新订单提醒','客户下单成功，订单已进入平台派单池','刚刚','blue'],['工厂已接单','平台已派单至成都联网工厂，开始打印','12 分钟前','green'],['打印完成','模型已完成打印并进入质检','35 分钟前','purple'],['待取件','产品已送达本店，请通知客户凭取件码取件','1 小时前','cyan'],['分润到账','上周分润已结算至门店账户','昨天','orange'],['系统公告','当天达订单截单时间调整为 14:00','2 天前','gray']].map(([a,b,t,c])=>`<div class="stat-line"><div class="sl-n" style="background:var(--blue-l);color:var(--blue)">◇</div><div class="sl-t"><b>${a}</b><div class="small muted">${b}</div></div><div class="small muted">${t}</div></div>`).join('')}
  </div></div>`;
}
function shopSettings() {
  const s = shopById(State.shop.shopId);
  return `<div class="page-head"><div><h2>店铺设置</h2><p>门店基础信息与营业状态</p></div></div>
  <div class="card"><div class="card-h"><h3>基础信息</h3><span class="tag ${s.status==='营业中'?'green':'gray'}">${s.status}</span></div><div class="card-b">
    <div class="grid" style="grid-template-columns:1fr 1fr">
      ${[['门店名称',esc(s.name)],['门店编号',s.id],['所在区域',s.area],['店主',esc(s.owner)],['联系电话',s.phone],['详细地址',esc(s.addr)],['入驻时间',s.since],['累计接单',s.orders+' 单']].map(([a,b])=>`<div class="kv"><span>${a}</span><b>${b}</b></div>`).join('')}
    </div>
    <div class="divider"></div><div class="row" style="gap:8px"><button class="btn" onclick="toast('营业状态已切换（演示）')">切换营业状态</button><button class="btn primary" onclick="setShopPage('qrcode')">查看接单码</button></div>
  </div></div>`;
}

/* =========================================================
   初始化
   ========================================================= */
document.addEventListener('DOMContentLoaded', () => {
  $('#gbSwitch').addEventListener('click', e => { const b = e.target.closest('.sw'); if (b) setView(b.dataset.view); });
  // 拖拽上传
  document.addEventListener('dragover', e => { const z = $('#dropZone'); if (z) { e.preventDefault(); z.classList.add('over'); } });
  document.addEventListener('dragleave', e => { const z = $('#dropZone'); if (z) z.classList.remove('over'); });
  document.addEventListener('drop', e => {
    const z = $('#dropZone'); if (!z) return;
    e.preventDefault(); z.classList.remove('over');
    if (e.dataTransfer.files.length) handleFiles(e.dataTransfer.files);
  });
  render();
  tick(); setInterval(tick, 1000);
});
