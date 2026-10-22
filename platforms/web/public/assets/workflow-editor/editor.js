// @__NO_SIDE_EFFECTS__
function Ss(e) {
  const t = /* @__PURE__ */ Object.create(null);
  for (const n of e.split(",")) t[n] = 1;
  return (n) => n in t;
}
const He = {}, Wn = [], Lt = () => {
}, Ya = () => !1, Qi = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // uppercase letter
(e.charCodeAt(2) > 122 || e.charCodeAt(2) < 97), Es = (e) => e.startsWith("onUpdate:"), ct = Object.assign, Cs = (e, t) => {
  const n = e.indexOf(t);
  n > -1 && e.splice(n, 1);
}, Ld = Object.prototype.hasOwnProperty, De = (e, t) => Ld.call(e, t), be = Array.isArray, Kn = (e) => Ko(e) === "[object Map]", uo = (e) => Ko(e) === "[object Set]", hl = (e) => Ko(e) === "[object Date]", Ee = (e) => typeof e == "function", Ke = (e) => typeof e == "string", At = (e) => typeof e == "symbol", ze = (e) => e !== null && typeof e == "object", Wa = (e) => (ze(e) || Ee(e)) && Ee(e.then) && Ee(e.catch), Ka = Object.prototype.toString, Ko = (e) => Ka.call(e), Fd = (e) => Ko(e).slice(8, -1), Xa = (e) => Ko(e) === "[object Object]", Ns = (e) => Ke(e) && e !== "NaN" && e[0] !== "-" && "" + parseInt(e, 10) === e, bo = /* @__PURE__ */ Ss(
  // the leading comma is intentional so empty string "" is also included
  ",key,ref,ref_for,ref_key,onVnodeBeforeMount,onVnodeMounted,onVnodeBeforeUpdate,onVnodeUpdated,onVnodeBeforeUnmount,onVnodeUnmounted"
), er = (e) => {
  const t = /* @__PURE__ */ Object.create(null);
  return ((n) => t[n] || (t[n] = e(n)));
}, Ud = /-\w/g, Tt = er(
  (e) => e.replace(Ud, (t) => t.slice(1).toUpperCase())
), Gd = /\B([A-Z])/g, bn = er(
  (e) => e.replace(Gd, "-$1").toLowerCase()
), tr = er((e) => e.charAt(0).toUpperCase() + e.slice(1)), Ir = er(
  (e) => e ? `on${tr(e)}` : ""
), on = (e, t) => !Object.is(e, t), xi = (e, ...t) => {
  for (let n = 0; n < e.length; n++)
    e[n](...t);
}, ja = (e, t, n, o = !1) => {
  Object.defineProperty(e, t, {
    configurable: !0,
    enumerable: !1,
    writable: o,
    value: n
  });
}, nr = (e) => {
  const t = parseFloat(e);
  return isNaN(t) ? e : t;
};
let pl;
const or = () => pl || (pl = typeof globalThis < "u" ? globalThis : typeof self < "u" ? self : typeof window < "u" ? window : typeof global < "u" ? global : {});
function it(e) {
  if (be(e)) {
    const t = {};
    for (let n = 0; n < e.length; n++) {
      const o = e[n], i = Ke(o) ? Xd(o) : it(o);
      if (i)
        for (const r in i)
          t[r] = i[r];
    }
    return t;
  } else if (Ke(e) || ze(e))
    return e;
}
const Yd = /;(?![^(]*\))/g, Wd = /:([^]+)/, Kd = /\/\*[^]*?\*\//g;
function Xd(e) {
  const t = {};
  return e.replace(Kd, "").split(Yd).forEach((n) => {
    if (n) {
      const o = n.split(Wd);
      o.length > 1 && (t[o[0].trim()] = o[1].trim());
    }
  }), t;
}
function Ze(e) {
  let t = "";
  if (Ke(e))
    t = e;
  else if (be(e))
    for (let n = 0; n < e.length; n++) {
      const o = Ze(e[n]);
      o && (t += o + " ");
    }
  else if (ze(e))
    for (const n in e)
      e[n] && (t += n + " ");
  return t.trim();
}
function gl(e) {
  if (!e) return null;
  let { class: t, style: n } = e;
  return t && !Ke(t) && (e.class = Ze(t)), n && (e.style = it(n)), e;
}
const jd = "itemscope,allowfullscreen,formnovalidate,ismap,nomodule,novalidate,readonly", Zd = /* @__PURE__ */ Ss(jd);
function Za(e) {
  return !!e || e === "";
}
function qd(e, t) {
  if (e.length !== t.length) return !1;
  let n = !0;
  for (let o = 0; n && o < e.length; o++)
    n = Xo(e[o], t[o]);
  return n;
}
function Xo(e, t) {
  if (e === t) return !0;
  let n = hl(e), o = hl(t);
  if (n || o)
    return n && o ? e.getTime() === t.getTime() : !1;
  if (n = At(e), o = At(t), n || o)
    return e === t;
  if (n = be(e), o = be(t), n || o)
    return n && o ? qd(e, t) : !1;
  if (n = ze(e), o = ze(t), n || o) {
    if (!n || !o)
      return !1;
    const i = Object.keys(e).length, r = Object.keys(t).length;
    if (i !== r)
      return !1;
    for (const s in e) {
      const l = e.hasOwnProperty(s), a = t.hasOwnProperty(s);
      if (l && !a || !l && a || !Xo(e[s], t[s]))
        return !1;
    }
  }
  return String(e) === String(t);
}
function ks(e, t) {
  return e.findIndex((n) => Xo(n, t));
}
const qa = (e) => !!(e && e.__v_isRef === !0), te = (e) => Ke(e) ? e : e == null ? "" : be(e) || ze(e) && (e.toString === Ka || !Ee(e.toString)) ? qa(e) ? te(e.value) : JSON.stringify(e, Ja, 2) : String(e), Ja = (e, t) => qa(t) ? Ja(e, t.value) : Kn(t) ? {
  [`Map(${t.size})`]: [...t.entries()].reduce(
    (n, [o, i], r) => (n[$r(o, r) + " =>"] = i, n),
    {}
  )
} : uo(t) ? {
  [`Set(${t.size})`]: [...t.values()].map((n) => $r(n))
} : At(t) ? $r(t) : ze(t) && !be(t) && !Xa(t) ? String(t) : t, $r = (e, t = "") => {
  var n;
  return (
    // Symbol.description in es2019+ so we need to cast here to pass
    // the lib: es2016 check
    At(e) ? `Symbol(${(n = e.description) != null ? n : t})` : e
  );
};
let lt;
class Qa {
  constructor(t = !1) {
    this.detached = t, this._active = !0, this._on = 0, this.effects = [], this.cleanups = [], this._isPaused = !1, this.parent = lt, !t && lt && (this.index = (lt.scopes || (lt.scopes = [])).push(
      this
    ) - 1);
  }
  get active() {
    return this._active;
  }
  pause() {
    if (this._active) {
      this._isPaused = !0;
      let t, n;
      if (this.scopes)
        for (t = 0, n = this.scopes.length; t < n; t++)
          this.scopes[t].pause();
      for (t = 0, n = this.effects.length; t < n; t++)
        this.effects[t].pause();
    }
  }
  /**
   * Resumes the effect scope, including all child scopes and effects.
   */
  resume() {
    if (this._active && this._isPaused) {
      this._isPaused = !1;
      let t, n;
      if (this.scopes)
        for (t = 0, n = this.scopes.length; t < n; t++)
          this.scopes[t].resume();
      for (t = 0, n = this.effects.length; t < n; t++)
        this.effects[t].resume();
    }
  }
  run(t) {
    if (this._active) {
      const n = lt;
      try {
        return lt = this, t();
      } finally {
        lt = n;
      }
    }
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  on() {
    ++this._on === 1 && (this.prevScope = lt, lt = this);
  }
  /**
   * This should only be called on non-detached scopes
   * @internal
   */
  off() {
    this._on > 0 && --this._on === 0 && (lt = this.prevScope, this.prevScope = void 0);
  }
  stop(t) {
    if (this._active) {
      this._active = !1;
      let n, o;
      for (n = 0, o = this.effects.length; n < o; n++)
        this.effects[n].stop();
      for (this.effects.length = 0, n = 0, o = this.cleanups.length; n < o; n++)
        this.cleanups[n]();
      if (this.cleanups.length = 0, this.scopes) {
        for (n = 0, o = this.scopes.length; n < o; n++)
          this.scopes[n].stop(!0);
        this.scopes.length = 0;
      }
      if (!this.detached && this.parent && !t) {
        const i = this.parent.scopes.pop();
        i && i !== this && (this.parent.scopes[this.index] = i, i.index = this.index);
      }
      this.parent = void 0;
    }
  }
}
function eu(e) {
  return new Qa(e);
}
function Ts() {
  return lt;
}
function Si(e, t = !1) {
  lt && lt.cleanups.push(e);
}
let Ue;
const Pr = /* @__PURE__ */ new WeakSet();
class tu {
  constructor(t) {
    this.fn = t, this.deps = void 0, this.depsTail = void 0, this.flags = 5, this.next = void 0, this.cleanup = void 0, this.scheduler = void 0, lt && lt.active && lt.effects.push(this);
  }
  pause() {
    this.flags |= 64;
  }
  resume() {
    this.flags & 64 && (this.flags &= -65, Pr.has(this) && (Pr.delete(this), this.trigger()));
  }
  /**
   * @internal
   */
  notify() {
    this.flags & 2 && !(this.flags & 32) || this.flags & 8 || ou(this);
  }
  run() {
    if (!(this.flags & 1))
      return this.fn();
    this.flags |= 2, vl(this), iu(this);
    const t = Ue, n = Pt;
    Ue = this, Pt = !0;
    try {
      return this.fn();
    } finally {
      ru(this), Ue = t, Pt = n, this.flags &= -3;
    }
  }
  stop() {
    if (this.flags & 1) {
      for (let t = this.deps; t; t = t.nextDep)
        $s(t);
      this.deps = this.depsTail = void 0, vl(this), this.onStop && this.onStop(), this.flags &= -2;
    }
  }
  trigger() {
    this.flags & 64 ? Pr.add(this) : this.scheduler ? this.scheduler() : this.runIfDirty();
  }
  /**
   * @internal
   */
  runIfDirty() {
    Jr(this) && this.run();
  }
  get dirty() {
    return Jr(this);
  }
}
let nu = 0, xo, So;
function ou(e, t = !1) {
  if (e.flags |= 8, t) {
    e.next = So, So = e;
    return;
  }
  e.next = xo, xo = e;
}
function Ms() {
  nu++;
}
function Is() {
  if (--nu > 0)
    return;
  if (So) {
    let t = So;
    for (So = void 0; t; ) {
      const n = t.next;
      t.next = void 0, t.flags &= -9, t = n;
    }
  }
  let e;
  for (; xo; ) {
    let t = xo;
    for (xo = void 0; t; ) {
      const n = t.next;
      if (t.next = void 0, t.flags &= -9, t.flags & 1)
        try {
          t.trigger();
        } catch (o) {
          e || (e = o);
        }
      t = n;
    }
  }
  if (e) throw e;
}
function iu(e) {
  for (let t = e.deps; t; t = t.nextDep)
    t.version = -1, t.prevActiveLink = t.dep.activeLink, t.dep.activeLink = t;
}
function ru(e) {
  let t, n = e.depsTail, o = n;
  for (; o; ) {
    const i = o.prevDep;
    o.version === -1 ? (o === n && (n = i), $s(o), Jd(o)) : t = o, o.dep.activeLink = o.prevActiveLink, o.prevActiveLink = void 0, o = i;
  }
  e.deps = t, e.depsTail = n;
}
function Jr(e) {
  for (let t = e.deps; t; t = t.nextDep)
    if (t.dep.version !== t.version || t.dep.computed && (su(t.dep.computed) || t.dep.version !== t.version))
      return !0;
  return !!e._dirty;
}
function su(e) {
  if (e.flags & 4 && !(e.flags & 16) || (e.flags &= -17, e.globalVersion === Po) || (e.globalVersion = Po, !e.isSSR && e.flags & 128 && (!e.deps && !e._dirty || !Jr(e))))
    return;
  e.flags |= 2;
  const t = e.dep, n = Ue, o = Pt;
  Ue = e, Pt = !0;
  try {
    iu(e);
    const i = e.fn(e._value);
    (t.version === 0 || on(i, e._value)) && (e.flags |= 128, e._value = i, t.version++);
  } catch (i) {
    throw t.version++, i;
  } finally {
    Ue = n, Pt = o, ru(e), e.flags &= -3;
  }
}
function $s(e, t = !1) {
  const { dep: n, prevSub: o, nextSub: i } = e;
  if (o && (o.nextSub = i, e.prevSub = void 0), i && (i.prevSub = o, e.nextSub = void 0), n.subs === e && (n.subs = o, !o && n.computed)) {
    n.computed.flags &= -5;
    for (let r = n.computed.deps; r; r = r.nextDep)
      $s(r, !0);
  }
  !t && !--n.sc && n.map && n.map.delete(n.key);
}
function Jd(e) {
  const { prevDep: t, nextDep: n } = e;
  t && (t.nextDep = n, e.prevDep = void 0), n && (n.prevDep = t, e.nextDep = void 0);
}
let Pt = !0;
const lu = [];
function sn() {
  lu.push(Pt), Pt = !1;
}
function ln() {
  const e = lu.pop();
  Pt = e === void 0 ? !0 : e;
}
function vl(e) {
  const { cleanup: t } = e;
  if (e.cleanup = void 0, t) {
    const n = Ue;
    Ue = void 0;
    try {
      t();
    } finally {
      Ue = n;
    }
  }
}
let Po = 0;
class Qd {
  constructor(t, n) {
    this.sub = t, this.dep = n, this.version = n.version, this.nextDep = this.prevDep = this.nextSub = this.prevSub = this.prevActiveLink = void 0;
  }
}
class ir {
  // TODO isolatedDeclarations "__v_skip"
  constructor(t) {
    this.computed = t, this.version = 0, this.activeLink = void 0, this.subs = void 0, this.map = void 0, this.key = void 0, this.sc = 0, this.__v_skip = !0;
  }
  track(t) {
    if (!Ue || !Pt || Ue === this.computed)
      return;
    let n = this.activeLink;
    if (n === void 0 || n.sub !== Ue)
      n = this.activeLink = new Qd(Ue, this), Ue.deps ? (n.prevDep = Ue.depsTail, Ue.depsTail.nextDep = n, Ue.depsTail = n) : Ue.deps = Ue.depsTail = n, au(n);
    else if (n.version === -1 && (n.version = this.version, n.nextDep)) {
      const o = n.nextDep;
      o.prevDep = n.prevDep, n.prevDep && (n.prevDep.nextDep = o), n.prevDep = Ue.depsTail, n.nextDep = void 0, Ue.depsTail.nextDep = n, Ue.depsTail = n, Ue.deps === n && (Ue.deps = o);
    }
    return n;
  }
  trigger(t) {
    this.version++, Po++, this.notify(t);
  }
  notify(t) {
    Ms();
    try {
      for (let n = this.subs; n; n = n.prevSub)
        n.sub.notify() && n.sub.dep.notify();
    } finally {
      Is();
    }
  }
}
function au(e) {
  if (e.dep.sc++, e.sub.flags & 4) {
    const t = e.dep.computed;
    if (t && !e.dep.subs) {
      t.flags |= 20;
      for (let o = t.deps; o; o = o.nextDep)
        au(o);
    }
    const n = e.dep.subs;
    n !== e && (e.prevSub = n, n && (n.nextSub = e)), e.dep.subs = e;
  }
}
const Ai = /* @__PURE__ */ new WeakMap(), $n = /* @__PURE__ */ Symbol(
  ""
), Qr = /* @__PURE__ */ Symbol(
  ""
), Ao = /* @__PURE__ */ Symbol(
  ""
);
function at(e, t, n) {
  if (Pt && Ue) {
    let o = Ai.get(e);
    o || Ai.set(e, o = /* @__PURE__ */ new Map());
    let i = o.get(n);
    i || (o.set(n, i = new ir()), i.map = o, i.key = n), i.track();
  }
}
function Jt(e, t, n, o, i, r) {
  const s = Ai.get(e);
  if (!s) {
    Po++;
    return;
  }
  const l = (a) => {
    a && a.trigger();
  };
  if (Ms(), t === "clear")
    s.forEach(l);
  else {
    const a = be(e), u = a && Ns(n);
    if (a && n === "length") {
      const c = Number(o);
      s.forEach((d, v) => {
        (v === "length" || v === Ao || !At(v) && v >= c) && l(d);
      });
    } else
      switch ((n !== void 0 || s.has(void 0)) && l(s.get(n)), u && l(s.get(Ao)), t) {
        case "add":
          a ? u && l(s.get("length")) : (l(s.get($n)), Kn(e) && l(s.get(Qr)));
          break;
        case "delete":
          a || (l(s.get($n)), Kn(e) && l(s.get(Qr)));
          break;
        case "set":
          Kn(e) && l(s.get($n));
          break;
      }
  }
  Is();
}
function ef(e, t) {
  const n = Ai.get(e);
  return n && n.get(t);
}
function Ln(e) {
  const t = Oe(e);
  return t === e ? t : (at(t, "iterate", Ao), kt(e) ? t : t.map(nt));
}
function rr(e) {
  return at(e = Oe(e), "iterate", Ao), e;
}
const tf = {
  __proto__: null,
  [Symbol.iterator]() {
    return Ar(this, Symbol.iterator, nt);
  },
  concat(...e) {
    return Ln(this).concat(
      ...e.map((t) => be(t) ? Ln(t) : t)
    );
  },
  entries() {
    return Ar(this, "entries", (e) => (e[1] = nt(e[1]), e));
  },
  every(e, t) {
    return jt(this, "every", e, t, void 0, arguments);
  },
  filter(e, t) {
    return jt(this, "filter", e, t, (n) => n.map(nt), arguments);
  },
  find(e, t) {
    return jt(this, "find", e, t, nt, arguments);
  },
  findIndex(e, t) {
    return jt(this, "findIndex", e, t, void 0, arguments);
  },
  findLast(e, t) {
    return jt(this, "findLast", e, t, nt, arguments);
  },
  findLastIndex(e, t) {
    return jt(this, "findLastIndex", e, t, void 0, arguments);
  },
  // flat, flatMap could benefit from ARRAY_ITERATE but are not straight-forward to implement
  forEach(e, t) {
    return jt(this, "forEach", e, t, void 0, arguments);
  },
  includes(...e) {
    return Or(this, "includes", e);
  },
  indexOf(...e) {
    return Or(this, "indexOf", e);
  },
  join(e) {
    return Ln(this).join(e);
  },
  // keys() iterator only reads `length`, no optimization required
  lastIndexOf(...e) {
    return Or(this, "lastIndexOf", e);
  },
  map(e, t) {
    return jt(this, "map", e, t, void 0, arguments);
  },
  pop() {
    return ho(this, "pop");
  },
  push(...e) {
    return ho(this, "push", e);
  },
  reduce(e, ...t) {
    return ml(this, "reduce", e, t);
  },
  reduceRight(e, ...t) {
    return ml(this, "reduceRight", e, t);
  },
  shift() {
    return ho(this, "shift");
  },
  // slice could use ARRAY_ITERATE but also seems to beg for range tracking
  some(e, t) {
    return jt(this, "some", e, t, void 0, arguments);
  },
  splice(...e) {
    return ho(this, "splice", e);
  },
  toReversed() {
    return Ln(this).toReversed();
  },
  toSorted(e) {
    return Ln(this).toSorted(e);
  },
  toSpliced(...e) {
    return Ln(this).toSpliced(...e);
  },
  unshift(...e) {
    return ho(this, "unshift", e);
  },
  values() {
    return Ar(this, "values", nt);
  }
};
function Ar(e, t, n) {
  const o = rr(e), i = o[t]();
  return o !== e && !kt(e) && (i._next = i.next, i.next = () => {
    const r = i._next();
    return r.done || (r.value = n(r.value)), r;
  }), i;
}
const nf = Array.prototype;
function jt(e, t, n, o, i, r) {
  const s = rr(e), l = s !== e && !kt(e), a = s[t];
  if (a !== nf[t]) {
    const d = a.apply(e, r);
    return l ? nt(d) : d;
  }
  let u = n;
  s !== e && (l ? u = function(d, v) {
    return n.call(this, nt(d), v, e);
  } : n.length > 2 && (u = function(d, v) {
    return n.call(this, d, v, e);
  }));
  const c = a.call(s, u, o);
  return l && i ? i(c) : c;
}
function ml(e, t, n, o) {
  const i = rr(e);
  let r = n;
  return i !== e && (kt(e) ? n.length > 3 && (r = function(s, l, a) {
    return n.call(this, s, l, a, e);
  }) : r = function(s, l, a) {
    return n.call(this, s, nt(l), a, e);
  }), i[t](r, ...o);
}
function Or(e, t, n) {
  const o = Oe(e);
  at(o, "iterate", Ao);
  const i = o[t](...n);
  return (i === -1 || i === !1) && Os(n[0]) ? (n[0] = Oe(n[0]), o[t](...n)) : i;
}
function ho(e, t, n = []) {
  sn(), Ms();
  const o = Oe(e)[t].apply(e, n);
  return Is(), ln(), o;
}
const of = /* @__PURE__ */ Ss("__proto__,__v_isRef,__isVue"), uu = new Set(
  /* @__PURE__ */ Object.getOwnPropertyNames(Symbol).filter((e) => e !== "arguments" && e !== "caller").map((e) => Symbol[e]).filter(At)
);
function rf(e) {
  At(e) || (e = String(e));
  const t = Oe(this);
  return at(t, "has", e), t.hasOwnProperty(e);
}
class cu {
  constructor(t = !1, n = !1) {
    this._isReadonly = t, this._isShallow = n;
  }
  get(t, n, o) {
    if (n === "__v_skip") return t.__v_skip;
    const i = this._isReadonly, r = this._isShallow;
    if (n === "__v_isReactive")
      return !i;
    if (n === "__v_isReadonly")
      return i;
    if (n === "__v_isShallow")
      return r;
    if (n === "__v_raw")
      return o === (i ? r ? gf : pu : r ? hu : fu).get(t) || // receiver is not the reactive proxy, but has the same prototype
      // this means the receiver is a user proxy of the reactive proxy
      Object.getPrototypeOf(t) === Object.getPrototypeOf(o) ? t : void 0;
    const s = be(t);
    if (!i) {
      let a;
      if (s && (a = tf[n]))
        return a;
      if (n === "hasOwnProperty")
        return rf;
    }
    const l = Reflect.get(
      t,
      n,
      // if this is a proxy wrapping a ref, return methods using the raw ref
      // as receiver so that we don't have to call `toRaw` on the ref in all
      // its class methods
      qe(t) ? t : o
    );
    if ((At(n) ? uu.has(n) : of(n)) || (i || at(t, "get", n), r))
      return l;
    if (qe(l)) {
      const a = s && Ns(n) ? l : l.value;
      return i && ze(a) ? Oi(a) : a;
    }
    return ze(l) ? i ? Oi(l) : sr(l) : l;
  }
}
class du extends cu {
  constructor(t = !1) {
    super(!1, t);
  }
  set(t, n, o, i) {
    let r = t[n];
    if (!this._isShallow) {
      const a = yn(r);
      if (!kt(o) && !yn(o) && (r = Oe(r), o = Oe(o)), !be(t) && qe(r) && !qe(o))
        return a || (r.value = o), !0;
    }
    const s = be(t) && Ns(n) ? Number(n) < t.length : De(t, n), l = Reflect.set(
      t,
      n,
      o,
      qe(t) ? t : i
    );
    return t === Oe(i) && (s ? on(o, r) && Jt(t, "set", n, o) : Jt(t, "add", n, o)), l;
  }
  deleteProperty(t, n) {
    const o = De(t, n);
    t[n];
    const i = Reflect.deleteProperty(t, n);
    return i && o && Jt(t, "delete", n, void 0), i;
  }
  has(t, n) {
    const o = Reflect.has(t, n);
    return (!At(n) || !uu.has(n)) && at(t, "has", n), o;
  }
  ownKeys(t) {
    return at(
      t,
      "iterate",
      be(t) ? "length" : $n
    ), Reflect.ownKeys(t);
  }
}
class sf extends cu {
  constructor(t = !1) {
    super(!0, t);
  }
  set(t, n) {
    return !0;
  }
  deleteProperty(t, n) {
    return !0;
  }
}
const lf = /* @__PURE__ */ new du(), af = /* @__PURE__ */ new sf(), uf = /* @__PURE__ */ new du(!0);
const es = (e) => e, ai = (e) => Reflect.getPrototypeOf(e);
function cf(e, t, n) {
  return function(...o) {
    const i = this.__v_raw, r = Oe(i), s = Kn(r), l = e === "entries" || e === Symbol.iterator && s, a = e === "keys" && s, u = i[e](...o), c = n ? es : t ? Di : nt;
    return !t && at(
      r,
      "iterate",
      a ? Qr : $n
    ), {
      // iterator protocol
      next() {
        const { value: d, done: v } = u.next();
        return v ? { value: d, done: v } : {
          value: l ? [c(d[0]), c(d[1])] : c(d),
          done: v
        };
      },
      // iterable protocol
      [Symbol.iterator]() {
        return this;
      }
    };
  };
}
function ui(e) {
  return function(...t) {
    return e === "delete" ? !1 : e === "clear" ? void 0 : this;
  };
}
function df(e, t) {
  const n = {
    get(i) {
      const r = this.__v_raw, s = Oe(r), l = Oe(i);
      e || (on(i, l) && at(s, "get", i), at(s, "get", l));
      const { has: a } = ai(s), u = t ? es : e ? Di : nt;
      if (a.call(s, i))
        return u(r.get(i));
      if (a.call(s, l))
        return u(r.get(l));
      r !== s && r.get(i);
    },
    get size() {
      const i = this.__v_raw;
      return !e && at(Oe(i), "iterate", $n), i.size;
    },
    has(i) {
      const r = this.__v_raw, s = Oe(r), l = Oe(i);
      return e || (on(i, l) && at(s, "has", i), at(s, "has", l)), i === l ? r.has(i) : r.has(i) || r.has(l);
    },
    forEach(i, r) {
      const s = this, l = s.__v_raw, a = Oe(l), u = t ? es : e ? Di : nt;
      return !e && at(a, "iterate", $n), l.forEach((c, d) => i.call(r, u(c), u(d), s));
    }
  };
  return ct(
    n,
    e ? {
      add: ui("add"),
      set: ui("set"),
      delete: ui("delete"),
      clear: ui("clear")
    } : {
      add(i) {
        !t && !kt(i) && !yn(i) && (i = Oe(i));
        const r = Oe(this);
        return ai(r).has.call(r, i) || (r.add(i), Jt(r, "add", i, i)), this;
      },
      set(i, r) {
        !t && !kt(r) && !yn(r) && (r = Oe(r));
        const s = Oe(this), { has: l, get: a } = ai(s);
        let u = l.call(s, i);
        u || (i = Oe(i), u = l.call(s, i));
        const c = a.call(s, i);
        return s.set(i, r), u ? on(r, c) && Jt(s, "set", i, r) : Jt(s, "add", i, r), this;
      },
      delete(i) {
        const r = Oe(this), { has: s, get: l } = ai(r);
        let a = s.call(r, i);
        a || (i = Oe(i), a = s.call(r, i)), l && l.call(r, i);
        const u = r.delete(i);
        return a && Jt(r, "delete", i, void 0), u;
      },
      clear() {
        const i = Oe(this), r = i.size !== 0, s = i.clear();
        return r && Jt(
          i,
          "clear",
          void 0,
          void 0
        ), s;
      }
    }
  ), [
    "keys",
    "values",
    "entries",
    Symbol.iterator
  ].forEach((i) => {
    n[i] = cf(i, e, t);
  }), n;
}
function Ps(e, t) {
  const n = df(e, t);
  return (o, i, r) => i === "__v_isReactive" ? !e : i === "__v_isReadonly" ? e : i === "__v_raw" ? o : Reflect.get(
    De(n, i) && i in o ? n : o,
    i,
    r
  );
}
const ff = {
  get: /* @__PURE__ */ Ps(!1, !1)
}, hf = {
  get: /* @__PURE__ */ Ps(!1, !0)
}, pf = {
  get: /* @__PURE__ */ Ps(!0, !1)
};
const fu = /* @__PURE__ */ new WeakMap(), hu = /* @__PURE__ */ new WeakMap(), pu = /* @__PURE__ */ new WeakMap(), gf = /* @__PURE__ */ new WeakMap();
function vf(e) {
  switch (e) {
    case "Object":
    case "Array":
      return 1;
    case "Map":
    case "Set":
    case "WeakMap":
    case "WeakSet":
      return 2;
    default:
      return 0;
  }
}
function mf(e) {
  return e.__v_skip || !Object.isExtensible(e) ? 0 : vf(Fd(e));
}
function sr(e) {
  return yn(e) ? e : As(
    e,
    !1,
    lf,
    ff,
    fu
  );
}
function yf(e) {
  return As(
    e,
    !1,
    uf,
    hf,
    hu
  );
}
function Oi(e) {
  return As(
    e,
    !0,
    af,
    pf,
    pu
  );
}
function As(e, t, n, o, i) {
  if (!ze(e) || e.__v_raw && !(t && e.__v_isReactive))
    return e;
  const r = mf(e);
  if (r === 0)
    return e;
  const s = i.get(e);
  if (s)
    return s;
  const l = new Proxy(
    e,
    r === 2 ? o : n
  );
  return i.set(e, l), l;
}
function Xn(e) {
  return yn(e) ? Xn(e.__v_raw) : !!(e && e.__v_isReactive);
}
function yn(e) {
  return !!(e && e.__v_isReadonly);
}
function kt(e) {
  return !!(e && e.__v_isShallow);
}
function Os(e) {
  return e ? !!e.__v_raw : !1;
}
function Oe(e) {
  const t = e && e.__v_raw;
  return t ? Oe(t) : e;
}
function Eo(e) {
  return !De(e, "__v_skip") && Object.isExtensible(e) && ja(e, "__v_skip", !0), e;
}
const nt = (e) => ze(e) ? sr(e) : e, Di = (e) => ze(e) ? Oi(e) : e;
function qe(e) {
  return e ? e.__v_isRef === !0 : !1;
}
function me(e) {
  return gu(e, !1);
}
function mn(e) {
  return gu(e, !0);
}
function gu(e, t) {
  return qe(e) ? e : new _f(e, t);
}
class _f {
  constructor(t, n) {
    this.dep = new ir(), this.__v_isRef = !0, this.__v_isShallow = !1, this._rawValue = n ? t : Oe(t), this._value = n ? t : nt(t), this.__v_isShallow = n;
  }
  get value() {
    return this.dep.track(), this._value;
  }
  set value(t) {
    const n = this._rawValue, o = this.__v_isShallow || kt(t) || yn(t);
    t = o ? t : Oe(t), on(t, n) && (this._rawValue = t, this._value = o ? t : nt(t), this.dep.trigger());
  }
}
function ue(e) {
  return qe(e) ? e.value : e;
}
function Me(e) {
  return Ee(e) ? e() : ue(e);
}
const wf = {
  get: (e, t, n) => t === "__v_raw" ? e : ue(Reflect.get(e, t, n)),
  set: (e, t, n, o) => {
    const i = e[t];
    return qe(i) && !qe(n) ? (i.value = n, !0) : Reflect.set(e, t, n, o);
  }
};
function vu(e) {
  return Xn(e) ? e : new Proxy(e, wf);
}
class bf {
  constructor(t) {
    this.__v_isRef = !0, this._value = void 0;
    const n = this.dep = new ir(), { get: o, set: i } = t(n.track.bind(n), n.trigger.bind(n));
    this._get = o, this._set = i;
  }
  get value() {
    return this._value = this._get();
  }
  set value(t) {
    this._set(t);
  }
}
function xf(e) {
  return new bf(e);
}
function Sf(e) {
  const t = be(e) ? new Array(e.length) : {};
  for (const n in e)
    t[n] = mu(e, n);
  return t;
}
class Ef {
  constructor(t, n, o) {
    this._object = t, this._key = n, this._defaultValue = o, this.__v_isRef = !0, this._value = void 0;
  }
  get value() {
    const t = this._object[this._key];
    return this._value = t === void 0 ? this._defaultValue : t;
  }
  set value(t) {
    this._object[this._key] = t;
  }
  get dep() {
    return ef(Oe(this._object), this._key);
  }
}
class Cf {
  constructor(t) {
    this._getter = t, this.__v_isRef = !0, this.__v_isReadonly = !0, this._value = void 0;
  }
  get value() {
    return this._value = this._getter();
  }
}
function Be(e, t, n) {
  return qe(e) ? e : Ee(e) ? new Cf(e) : ze(e) && arguments.length > 1 ? mu(e, t, n) : me(e);
}
function mu(e, t, n) {
  const o = e[t];
  return qe(o) ? o : new Ef(e, t, n);
}
class Nf {
  constructor(t, n, o) {
    this.fn = t, this.setter = n, this._value = void 0, this.dep = new ir(this), this.__v_isRef = !0, this.deps = void 0, this.depsTail = void 0, this.flags = 16, this.globalVersion = Po - 1, this.next = void 0, this.effect = this, this.__v_isReadonly = !n, this.isSSR = o;
  }
  /**
   * @internal
   */
  notify() {
    if (this.flags |= 16, !(this.flags & 8) && // avoid infinite self recursion
    Ue !== this)
      return ou(this, !0), !0;
  }
  get value() {
    const t = this.dep.track();
    return su(this), t && (t.version = this.dep.version), this._value;
  }
  set value(t) {
    this.setter && this.setter(t);
  }
}
function kf(e, t, n = !1) {
  let o, i;
  return Ee(e) ? o = e : (o = e.get, i = e.set), new Nf(o, i, n);
}
const ci = {}, Ri = /* @__PURE__ */ new WeakMap();
let kn;
function Tf(e, t = !1, n = kn) {
  if (n) {
    let o = Ri.get(n);
    o || Ri.set(n, o = []), o.push(e);
  }
}
function Mf(e, t, n = He) {
  const { immediate: o, deep: i, once: r, scheduler: s, augmentJob: l, call: a } = n, u = (k) => i ? k : kt(k) || i === !1 || i === 0 ? Qt(k, 1) : Qt(k);
  let c, d, v, m, T = !1, N = !1;
  if (qe(e) ? (d = () => e.value, T = kt(e)) : Xn(e) ? (d = () => u(e), T = !0) : be(e) ? (N = !0, T = e.some((k) => Xn(k) || kt(k)), d = () => e.map((k) => {
    if (qe(k))
      return k.value;
    if (Xn(k))
      return u(k);
    if (Ee(k))
      return a ? a(k, 2) : k();
  })) : Ee(e) ? t ? d = a ? () => a(e, 2) : e : d = () => {
    if (v) {
      sn();
      try {
        v();
      } finally {
        ln();
      }
    }
    const k = kn;
    kn = c;
    try {
      return a ? a(e, 3, [m]) : e(m);
    } finally {
      kn = k;
    }
  } : d = Lt, t && i) {
    const k = d, Y = i === !0 ? 1 / 0 : i;
    d = () => Qt(k(), Y);
  }
  const I = Ts(), P = () => {
    c.stop(), I && I.active && Cs(I.effects, c);
  };
  if (r && t) {
    const k = t;
    t = (...Y) => {
      k(...Y), P();
    };
  }
  let z = N ? new Array(e.length).fill(ci) : ci;
  const E = (k) => {
    if (!(!(c.flags & 1) || !c.dirty && !k))
      if (t) {
        const Y = c.run();
        if (i || T || (N ? Y.some((q, J) => on(q, z[J])) : on(Y, z))) {
          v && v();
          const q = kn;
          kn = c;
          try {
            const J = [
              Y,
              // pass undefined as the old value when it's changed for the first time
              z === ci ? void 0 : N && z[0] === ci ? [] : z,
              m
            ];
            z = Y, a ? a(t, 3, J) : (
              // @ts-expect-error
              t(...J)
            );
          } finally {
            kn = q;
          }
        }
      } else
        c.run();
  };
  return l && l(E), c = new tu(d), c.scheduler = s ? () => s(E, !1) : E, m = (k) => Tf(k, !1, c), v = c.onStop = () => {
    const k = Ri.get(c);
    if (k) {
      if (a)
        a(k, 4);
      else
        for (const Y of k) Y();
      Ri.delete(c);
    }
  }, t ? o ? E(!0) : z = c.run() : s ? s(E.bind(null, !0), !0) : c.run(), P.pause = c.pause.bind(c), P.resume = c.resume.bind(c), P.stop = P, P;
}
function Qt(e, t = 1 / 0, n) {
  if (t <= 0 || !ze(e) || e.__v_skip || (n = n || /* @__PURE__ */ new Map(), (n.get(e) || 0) >= t))
    return e;
  if (n.set(e, t), t--, qe(e))
    Qt(e.value, t, n);
  else if (be(e))
    for (let o = 0; o < e.length; o++)
      Qt(e[o], t, n);
  else if (uo(e) || Kn(e))
    e.forEach((o) => {
      Qt(o, t, n);
    });
  else if (Xa(e)) {
    for (const o in e)
      Qt(e[o], t, n);
    for (const o of Object.getOwnPropertySymbols(e))
      Object.prototype.propertyIsEnumerable.call(e, o) && Qt(e[o], t, n);
  }
  return e;
}
function jo(e, t, n, o) {
  try {
    return o ? e(...o) : e();
  } catch (i) {
    lr(i, t, n);
  }
}
function Gt(e, t, n, o) {
  if (Ee(e)) {
    const i = jo(e, t, n, o);
    return i && Wa(i) && i.catch((r) => {
      lr(r, t, n);
    }), i;
  }
  if (be(e)) {
    const i = [];
    for (let r = 0; r < e.length; r++)
      i.push(Gt(e[r], t, n, o));
    return i;
  }
}
function lr(e, t, n, o = !0) {
  const i = t ? t.vnode : null, { errorHandler: r, throwUnhandledErrorInProduction: s } = t && t.appContext.config || He;
  if (t) {
    let l = t.parent;
    const a = t.proxy, u = `https://vuejs.org/error-reference/#runtime-${n}`;
    for (; l; ) {
      const c = l.ec;
      if (c) {
        for (let d = 0; d < c.length; d++)
          if (c[d](e, a, u) === !1)
            return;
      }
      l = l.parent;
    }
    if (r) {
      sn(), jo(r, null, 10, [
        e,
        a,
        u
      ]), ln();
      return;
    }
  }
  If(e, n, i, o, s);
}
function If(e, t, n, o = !0, i = !1) {
  if (i)
    throw e;
  console.error(e);
}
const vt = [];
let Rt = -1;
const jn = [];
let hn = null, Gn = 0;
const yu = /* @__PURE__ */ Promise.resolve();
let Vi = null;
function mt(e) {
  const t = Vi || yu;
  return e ? t.then(this ? e.bind(this) : e) : t;
}
function $f(e) {
  let t = Rt + 1, n = vt.length;
  for (; t < n; ) {
    const o = t + n >>> 1, i = vt[o], r = Oo(i);
    r < e || r === e && i.flags & 2 ? t = o + 1 : n = o;
  }
  return t;
}
function Ds(e) {
  if (!(e.flags & 1)) {
    const t = Oo(e), n = vt[vt.length - 1];
    !n || // fast path when the job id is larger than the tail
    !(e.flags & 2) && t >= Oo(n) ? vt.push(e) : vt.splice($f(t), 0, e), e.flags |= 1, _u();
  }
}
function _u() {
  Vi || (Vi = yu.then(bu));
}
function Pf(e) {
  be(e) ? jn.push(...e) : hn && e.id === -1 ? hn.splice(Gn + 1, 0, e) : e.flags & 1 || (jn.push(e), e.flags |= 1), _u();
}
function yl(e, t, n = Rt + 1) {
  for (; n < vt.length; n++) {
    const o = vt[n];
    if (o && o.flags & 2) {
      if (e && o.id !== e.uid)
        continue;
      vt.splice(n, 1), n--, o.flags & 4 && (o.flags &= -2), o(), o.flags & 4 || (o.flags &= -2);
    }
  }
}
function wu(e) {
  if (jn.length) {
    const t = [...new Set(jn)].sort(
      (n, o) => Oo(n) - Oo(o)
    );
    if (jn.length = 0, hn) {
      hn.push(...t);
      return;
    }
    for (hn = t, Gn = 0; Gn < hn.length; Gn++) {
      const n = hn[Gn];
      n.flags & 4 && (n.flags &= -2), n.flags & 8 || n(), n.flags &= -2;
    }
    hn = null, Gn = 0;
  }
}
const Oo = (e) => e.id == null ? e.flags & 2 ? -1 : 1 / 0 : e.id;
function bu(e) {
  try {
    for (Rt = 0; Rt < vt.length; Rt++) {
      const t = vt[Rt];
      t && !(t.flags & 8) && (t.flags & 4 && (t.flags &= -2), jo(
        t,
        t.i,
        t.i ? 15 : 14
      ), t.flags & 4 || (t.flags &= -2));
    }
  } finally {
    for (; Rt < vt.length; Rt++) {
      const t = vt[Rt];
      t && (t.flags &= -2);
    }
    Rt = -1, vt.length = 0, wu(), Vi = null, (vt.length || jn.length) && bu();
  }
}
let ot = null, xu = null;
function Bi(e) {
  const t = ot;
  return ot = e, xu = e && e.type.__scopeId || null, t;
}
function wt(e, t = ot, n) {
  if (!t || e._n)
    return e;
  const o = (...i) => {
    o._d && Li(-1);
    const r = Bi(t);
    let s;
    try {
      s = e(...i);
    } finally {
      Bi(r), o._d && Li(1);
    }
    return s;
  };
  return o._n = !0, o._c = !0, o._d = !0, o;
}
function je(e, t) {
  if (ot === null)
    return e;
  const n = fr(ot), o = e.dirs || (e.dirs = []);
  for (let i = 0; i < t.length; i++) {
    let [r, s, l, a = He] = t[i];
    r && (Ee(r) && (r = {
      mounted: r,
      updated: r
    }), r.deep && Qt(s), o.push({
      dir: r,
      instance: n,
      value: s,
      oldValue: void 0,
      arg: l,
      modifiers: a
    }));
  }
  return e;
}
function En(e, t, n, o) {
  const i = e.dirs, r = t && t.dirs;
  for (let s = 0; s < i.length; s++) {
    const l = i[s];
    r && (l.oldValue = r[s].value);
    let a = l.dir[o];
    a && (sn(), Gt(a, n, 8, [
      e.el,
      l,
      e,
      t
    ]), ln());
  }
}
const Su = /* @__PURE__ */ Symbol("_vte"), Af = (e) => e.__isTeleport, Co = (e) => e && (e.disabled || e.disabled === ""), _l = (e) => e && (e.defer || e.defer === ""), wl = (e) => typeof SVGElement < "u" && e instanceof SVGElement, bl = (e) => typeof MathMLElement == "function" && e instanceof MathMLElement, ts = (e, t) => {
  const n = e && e.to;
  return Ke(n) ? t ? t(n) : null : n;
}, Eu = {
  name: "Teleport",
  __isTeleport: !0,
  process(e, t, n, o, i, r, s, l, a, u) {
    const {
      mc: c,
      pc: d,
      pbc: v,
      o: { insert: m, querySelector: T, createText: N, createComment: I }
    } = u, P = Co(t.props);
    let { shapeFlag: z, children: E, dynamicChildren: k } = t;
    if (e == null) {
      const Y = t.el = N(""), q = t.anchor = N("");
      m(Y, n, o), m(q, n, o);
      const J = (se, ee) => {
        z & 16 && c(
          E,
          se,
          ee,
          i,
          r,
          s,
          l,
          a
        );
      }, Z = () => {
        const se = t.target = ts(t.props, T), ee = Cu(se, t, N, m);
        se && (s !== "svg" && wl(se) ? s = "svg" : s !== "mathml" && bl(se) && (s = "mathml"), i && i.isCE && (i.ce._teleportTargets || (i.ce._teleportTargets = /* @__PURE__ */ new Set())).add(se), P || (J(se, ee), Ei(t, !1)));
      };
      P && (J(n, q), Ei(t, !0)), _l(t.props) ? (t.el.__isMounted = !1, gt(() => {
        Z(), delete t.el.__isMounted;
      }, r)) : Z();
    } else {
      if (_l(t.props) && e.el.__isMounted === !1) {
        gt(() => {
          Eu.process(
            e,
            t,
            n,
            o,
            i,
            r,
            s,
            l,
            a,
            u
          );
        }, r);
        return;
      }
      t.el = e.el, t.targetStart = e.targetStart;
      const Y = t.anchor = e.anchor, q = t.target = e.target, J = t.targetAnchor = e.targetAnchor, Z = Co(e.props), se = Z ? n : q, ee = Z ? Y : J;
      if (s === "svg" || wl(q) ? s = "svg" : (s === "mathml" || bl(q)) && (s = "mathml"), k ? (v(
        e.dynamicChildren,
        k,
        se,
        i,
        r,
        s,
        l
      ), Hs(e, t, !0)) : a || d(
        e,
        t,
        se,
        ee,
        i,
        r,
        s,
        l,
        !1
      ), P)
        Z ? t.props && e.props && t.props.to !== e.props.to && (t.props.to = e.props.to) : di(
          t,
          n,
          Y,
          u,
          1
        );
      else if ((t.props && t.props.to) !== (e.props && e.props.to)) {
        const j = t.target = ts(
          t.props,
          T
        );
        j && di(
          t,
          j,
          null,
          u,
          0
        );
      } else Z && di(
        t,
        q,
        J,
        u,
        1
      );
      Ei(t, P);
    }
  },
  remove(e, t, n, { um: o, o: { remove: i } }, r) {
    const {
      shapeFlag: s,
      children: l,
      anchor: a,
      targetStart: u,
      targetAnchor: c,
      target: d,
      props: v
    } = e;
    if (d && (i(u), i(c)), r && i(a), s & 16) {
      const m = r || !Co(v);
      for (let T = 0; T < l.length; T++) {
        const N = l[T];
        o(
          N,
          t,
          n,
          m,
          !!N.dynamicChildren
        );
      }
    }
  },
  move: di,
  hydrate: Of
};
function di(e, t, n, { o: { insert: o }, m: i }, r = 2) {
  r === 0 && o(e.targetAnchor, t, n);
  const { el: s, anchor: l, shapeFlag: a, children: u, props: c } = e, d = r === 2;
  if (d && o(s, t, n), (!d || Co(c)) && a & 16)
    for (let v = 0; v < u.length; v++)
      i(
        u[v],
        t,
        n,
        2
      );
  d && o(l, t, n);
}
function Of(e, t, n, o, i, r, {
  o: { nextSibling: s, parentNode: l, querySelector: a, insert: u, createText: c }
}, d) {
  function v(N, I, P, z) {
    I.anchor = d(
      s(N),
      I,
      l(N),
      n,
      o,
      i,
      r
    ), I.targetStart = P, I.targetAnchor = z;
  }
  const m = t.target = ts(
    t.props,
    a
  ), T = Co(t.props);
  if (m) {
    const N = m._lpa || m.firstChild;
    if (t.shapeFlag & 16)
      if (T)
        v(
          e,
          t,
          N,
          N && s(N)
        );
      else {
        t.anchor = s(e);
        let I = N;
        for (; I; ) {
          if (I && I.nodeType === 8) {
            if (I.data === "teleport start anchor")
              t.targetStart = I;
            else if (I.data === "teleport anchor") {
              t.targetAnchor = I, m._lpa = t.targetAnchor && s(t.targetAnchor);
              break;
            }
          }
          I = s(I);
        }
        t.targetAnchor || Cu(m, t, c, u), d(
          N && s(N),
          t,
          m,
          n,
          o,
          i,
          r
        );
      }
    Ei(t, T);
  } else T && t.shapeFlag & 16 && v(e, t, e, s(e));
  return t.anchor && s(t.anchor);
}
const Df = Eu;
function Ei(e, t) {
  const n = e.ctx;
  if (n && n.ut) {
    let o, i;
    for (t ? (o = e.el, i = e.anchor) : (o = e.targetStart, i = e.targetAnchor); o && o !== i; )
      o.nodeType === 1 && o.setAttribute("data-v-owner", n.uid), o = o.nextSibling;
    n.ut();
  }
}
function Cu(e, t, n, o) {
  const i = t.targetStart = n(""), r = t.targetAnchor = n("");
  return i[Su] = r, e && (o(i, e), o(r, e)), r;
}
const Rf = /* @__PURE__ */ Symbol("_leaveCb");
function Rs(e, t) {
  e.shapeFlag & 6 && e.component ? (e.transition = t, Rs(e.component.subTree, t)) : e.shapeFlag & 128 ? (e.ssContent.transition = t.clone(e.ssContent), e.ssFallback.transition = t.clone(e.ssFallback)) : e.transition = t;
}
// @__NO_SIDE_EFFECTS__
function Le(e, t) {
  return Ee(e) ? (
    // #8236: extend call and options.name access are considered side-effects
    // by Rollup, so we have to wrap it in a pure-annotated IIFE.
    ct({ name: e.name }, t, { setup: e })
  ) : e;
}
function Nu(e) {
  e.ids = [e.ids[0] + e.ids[2]++ + "-", 0, 0];
}
const zi = /* @__PURE__ */ new WeakMap();
function No(e, t, n, o, i = !1) {
  if (be(e)) {
    e.forEach(
      (T, N) => No(
        T,
        t && (be(t) ? t[N] : t),
        n,
        o,
        i
      )
    );
    return;
  }
  if (Zn(o) && !i) {
    o.shapeFlag & 512 && o.type.__asyncResolved && o.component.subTree.component && No(e, t, n, o.component.subTree);
    return;
  }
  const r = o.shapeFlag & 4 ? fr(o.component) : o.el, s = i ? null : r, { i: l, r: a } = e, u = t && t.r, c = l.refs === He ? l.refs = {} : l.refs, d = l.setupState, v = Oe(d), m = d === He ? Ya : (T) => De(v, T);
  if (u != null && u !== a) {
    if (xl(t), Ke(u))
      c[u] = null, m(u) && (d[u] = null);
    else if (qe(u)) {
      u.value = null;
      const T = t;
      T.k && (c[T.k] = null);
    }
  }
  if (Ee(a))
    jo(a, l, 12, [s, c]);
  else {
    const T = Ke(a), N = qe(a);
    if (T || N) {
      const I = () => {
        if (e.f) {
          const P = T ? m(a) ? d[a] : c[a] : a.value;
          if (i)
            be(P) && Cs(P, r);
          else if (be(P))
            P.includes(r) || P.push(r);
          else if (T)
            c[a] = [r], m(a) && (d[a] = c[a]);
          else {
            const z = [r];
            a.value = z, e.k && (c[e.k] = z);
          }
        } else T ? (c[a] = s, m(a) && (d[a] = s)) : N && (a.value = s, e.k && (c[e.k] = s));
      };
      if (s) {
        const P = () => {
          I(), zi.delete(e);
        };
        P.id = -1, zi.set(e, P), gt(P, n);
      } else
        xl(e), I();
    }
  }
}
function xl(e) {
  const t = zi.get(e);
  t && (t.flags |= 8, zi.delete(e));
}
or().requestIdleCallback;
or().cancelIdleCallback;
const Zn = (e) => !!e.type.__asyncLoader, ku = (e) => e.type.__isKeepAlive;
function Vf(e, t) {
  Tu(e, "a", t);
}
function Bf(e, t) {
  Tu(e, "da", t);
}
function Tu(e, t, n = ut) {
  const o = e.__wdc || (e.__wdc = () => {
    let i = n;
    for (; i; ) {
      if (i.isDeactivated)
        return;
      i = i.parent;
    }
    return e();
  });
  if (ar(t, o, n), n) {
    let i = n.parent;
    for (; i && i.parent; )
      ku(i.parent.vnode) && zf(o, t, n, i), i = i.parent;
  }
}
function zf(e, t, n, o) {
  const i = ar(
    t,
    e,
    o,
    !0
    /* prepend */
  );
  Vs(() => {
    Cs(o[t], i);
  }, n);
}
function ar(e, t, n = ut, o = !1) {
  if (n) {
    const i = n[e] || (n[e] = []), r = t.__weh || (t.__weh = (...s) => {
      sn();
      const l = Zo(n), a = Gt(t, n, e, s);
      return l(), ln(), a;
    });
    return o ? i.unshift(r) : i.push(r), r;
  }
}
const cn = (e) => (t, n = ut) => {
  (!Ro || e === "sp") && ar(e, (...o) => t(...o), n);
}, Mu = cn("bm"), Yt = cn("m"), Hf = cn(
  "bu"
), Lf = cn("u"), ur = cn(
  "bum"
), Vs = cn("um"), Ff = cn(
  "sp"
), Uf = cn("rtg"), Gf = cn("rtc");
function Yf(e, t = ut) {
  ar("ec", e, t);
}
const Iu = "components";
function $u(e, t) {
  return Au(Iu, e, !0, t) || e;
}
const Pu = /* @__PURE__ */ Symbol.for("v-ndc");
function Yn(e) {
  return Ke(e) ? Au(Iu, e, !1) || e : e || Pu;
}
function Au(e, t, n = !0, o = !1) {
  const i = ot || ut;
  if (i) {
    const r = i.type;
    {
      const l = Ph(
        r,
        !1
      );
      if (l && (l === t || l === Tt(t) || l === tr(Tt(t))))
        return r;
    }
    const s = (
      // local registration
      // check instance[type] first which is resolved for options API
      Sl(i[e] || r[e], t) || // global registration
      Sl(i.appContext[e], t)
    );
    return !s && o ? r : s;
  }
}
function Sl(e, t) {
  return e && (e[t] || e[Tt(t)] || e[tr(Tt(t))]);
}
function Ve(e, t, n, o) {
  let i;
  const r = n && n[o], s = be(e);
  if (s || Ke(e)) {
    const l = s && Xn(e);
    let a = !1, u = !1;
    l && (a = !kt(e), u = yn(e), e = rr(e)), i = new Array(e.length);
    for (let c = 0, d = e.length; c < d; c++)
      i[c] = t(
        a ? u ? Di(nt(e[c])) : nt(e[c]) : e[c],
        c,
        void 0,
        r && r[c]
      );
  } else if (typeof e == "number") {
    i = new Array(e);
    for (let l = 0; l < e; l++)
      i[l] = t(l + 1, l, void 0, r && r[l]);
  } else if (ze(e))
    if (e[Symbol.iterator])
      i = Array.from(
        e,
        (l, a) => t(l, a, void 0, r && r[a])
      );
    else {
      const l = Object.keys(e);
      i = new Array(l.length);
      for (let a = 0, u = l.length; a < u; a++) {
        const c = l[a];
        i[a] = t(e[c], c, a, r && r[a]);
      }
    }
  else
    i = [];
  return n && (n[o] = i), i;
}
function Ge(e, t, n = {}, o, i) {
  if (ot.ce || ot.parent && Zn(ot.parent) && ot.parent.ce) {
    const u = Object.keys(n).length > 0;
    return t !== "default" && (n.name = t), $(), Xe(
      ge,
      null,
      [Pe("slot", n, o && o())],
      u ? -2 : 64
    );
  }
  let r = e[t];
  r && r._c && (r._d = !1), $();
  const s = r && Ou(r(n)), l = n.key || // slot content array of a dynamic conditional slot may have a branch
  // key attached in the `createSlots` helper, respect that
  s && s.key, a = Xe(
    ge,
    {
      key: (l && !At(l) ? l : `_${t}`) + // #7256 force differentiate fallback content from actual content
      (!s && o ? "_fb" : "")
    },
    s || (o ? o() : []),
    s && e._ === 1 ? 64 : -2
  );
  return a.scopeId && (a.slotScopeIds = [a.scopeId + "-s"]), r && r._c && (r._d = !0), a;
}
function Ou(e) {
  return e.some((t) => Do(t) ? !(t.type === an || t.type === ge && !Ou(t.children)) : !0) ? e : null;
}
const ns = (e) => e ? ec(e) ? fr(e) : ns(e.parent) : null, ko = (
  // Move PURE marker to new line to workaround compiler discarding it
  // due to type annotation
  /* @__PURE__ */ ct(/* @__PURE__ */ Object.create(null), {
    $: (e) => e,
    $el: (e) => e.vnode.el,
    $data: (e) => e.data,
    $props: (e) => e.props,
    $attrs: (e) => e.attrs,
    $slots: (e) => e.slots,
    $refs: (e) => e.refs,
    $parent: (e) => ns(e.parent),
    $root: (e) => ns(e.root),
    $host: (e) => e.ce,
    $emit: (e) => e.emit,
    $options: (e) => Vu(e),
    $forceUpdate: (e) => e.f || (e.f = () => {
      Ds(e.update);
    }),
    $nextTick: (e) => e.n || (e.n = mt.bind(e.proxy)),
    $watch: (e) => gh.bind(e)
  })
), Dr = (e, t) => e !== He && !e.__isScriptSetup && De(e, t), Wf = {
  get({ _: e }, t) {
    if (t === "__v_skip")
      return !0;
    const { ctx: n, setupState: o, data: i, props: r, accessCache: s, type: l, appContext: a } = e;
    let u;
    if (t[0] !== "$") {
      const m = s[t];
      if (m !== void 0)
        switch (m) {
          case 1:
            return o[t];
          case 2:
            return i[t];
          case 4:
            return n[t];
          case 3:
            return r[t];
        }
      else {
        if (Dr(o, t))
          return s[t] = 1, o[t];
        if (i !== He && De(i, t))
          return s[t] = 2, i[t];
        if (
          // only cache other properties when instance has declared (thus stable)
          // props
          (u = e.propsOptions[0]) && De(u, t)
        )
          return s[t] = 3, r[t];
        if (n !== He && De(n, t))
          return s[t] = 4, n[t];
        os && (s[t] = 0);
      }
    }
    const c = ko[t];
    let d, v;
    if (c)
      return t === "$attrs" && at(e.attrs, "get", ""), c(e);
    if (
      // css module (injected by vue-loader)
      (d = l.__cssModules) && (d = d[t])
    )
      return d;
    if (n !== He && De(n, t))
      return s[t] = 4, n[t];
    if (
      // global properties
      v = a.config.globalProperties, De(v, t)
    )
      return v[t];
  },
  set({ _: e }, t, n) {
    const { data: o, setupState: i, ctx: r } = e;
    return Dr(i, t) ? (i[t] = n, !0) : o !== He && De(o, t) ? (o[t] = n, !0) : De(e.props, t) || t[0] === "$" && t.slice(1) in e ? !1 : (r[t] = n, !0);
  },
  has({
    _: { data: e, setupState: t, accessCache: n, ctx: o, appContext: i, propsOptions: r, type: s }
  }, l) {
    let a, u;
    return !!(n[l] || e !== He && l[0] !== "$" && De(e, l) || Dr(t, l) || (a = r[0]) && De(a, l) || De(o, l) || De(ko, l) || De(i.config.globalProperties, l) || (u = s.__cssModules) && u[l]);
  },
  defineProperty(e, t, n) {
    return n.get != null ? e._.accessCache[t] = 0 : De(n, "value") && this.set(e, t, n.value, null), Reflect.defineProperty(e, t, n);
  }
};
function Kf() {
  return Du().slots;
}
function Xf() {
  return Du().attrs;
}
function Du(e) {
  const t = xn();
  return t.setupContext || (t.setupContext = nc(t));
}
function El(e) {
  return be(e) ? e.reduce(
    (t, n) => (t[n] = null, t),
    {}
  ) : e;
}
function jf(e, t) {
  const n = {};
  for (const o in e)
    t.includes(o) || Object.defineProperty(n, o, {
      enumerable: !0,
      get: () => e[o]
    });
  return n;
}
let os = !0;
function Zf(e) {
  const t = Vu(e), n = e.proxy, o = e.ctx;
  os = !1, t.beforeCreate && Cl(t.beforeCreate, e, "bc");
  const {
    // state
    data: i,
    computed: r,
    methods: s,
    watch: l,
    provide: a,
    inject: u,
    // lifecycle
    created: c,
    beforeMount: d,
    mounted: v,
    beforeUpdate: m,
    updated: T,
    activated: N,
    deactivated: I,
    beforeDestroy: P,
    beforeUnmount: z,
    destroyed: E,
    unmounted: k,
    render: Y,
    renderTracked: q,
    renderTriggered: J,
    errorCaptured: Z,
    serverPrefetch: se,
    // public API
    expose: ee,
    inheritAttrs: j,
    // assets
    components: A,
    directives: ae,
    filters: M
  } = t;
  if (u && qf(u, o, null), s)
    for (const H in s) {
      const L = s[H];
      Ee(L) && (o[H] = L.bind(n));
    }
  if (i) {
    const H = i.call(n, n);
    ze(H) && (e.data = sr(H));
  }
  if (os = !0, r)
    for (const H in r) {
      const L = r[H], Q = Ee(L) ? L.bind(n, n) : Ee(L.get) ? L.get.bind(n, n) : Lt, ne = !Ee(L) && Ee(L.set) ? L.set.bind(n) : Lt, le = _e({
        get: Q,
        set: ne
      });
      Object.defineProperty(o, H, {
        enumerable: !0,
        configurable: !0,
        get: () => le.value,
        set: (fe) => le.value = fe
      });
    }
  if (l)
    for (const H in l)
      Ru(l[H], o, n, H);
  if (a) {
    const H = Ee(a) ? a.call(n) : a;
    Reflect.ownKeys(H).forEach((L) => {
      On(L, H[L]);
    });
  }
  c && Cl(c, e, "c");
  function O(H, L) {
    be(L) ? L.forEach((Q) => H(Q.bind(n))) : L && H(L.bind(n));
  }
  if (O(Mu, d), O(Yt, v), O(Hf, m), O(Lf, T), O(Vf, N), O(Bf, I), O(Yf, Z), O(Gf, q), O(Uf, J), O(ur, z), O(Vs, k), O(Ff, se), be(ee))
    if (ee.length) {
      const H = e.exposed || (e.exposed = {});
      ee.forEach((L) => {
        Object.defineProperty(H, L, {
          get: () => n[L],
          set: (Q) => n[L] = Q,
          enumerable: !0
        });
      });
    } else e.exposed || (e.exposed = {});
  Y && e.render === Lt && (e.render = Y), j != null && (e.inheritAttrs = j), A && (e.components = A), ae && (e.directives = ae), se && Nu(e);
}
function qf(e, t, n = Lt) {
  be(e) && (e = is(e));
  for (const o in e) {
    const i = e[o];
    let r;
    ze(i) ? "default" in i ? r = Ft(
      i.from || o,
      i.default,
      !0
    ) : r = Ft(i.from || o) : r = Ft(i), qe(r) ? Object.defineProperty(t, o, {
      enumerable: !0,
      configurable: !0,
      get: () => r.value,
      set: (s) => r.value = s
    }) : t[o] = r;
  }
}
function Cl(e, t, n) {
  Gt(
    be(e) ? e.map((o) => o.bind(t.proxy)) : e.bind(t.proxy),
    t,
    n
  );
}
function Ru(e, t, n, o) {
  let i = o.includes(".") ? ju(n, o) : () => n[o];
  if (Ke(e)) {
    const r = t[e];
    Ee(r) && Ie(i, r);
  } else if (Ee(e))
    Ie(i, e.bind(n));
  else if (ze(e))
    if (be(e))
      e.forEach((r) => Ru(r, t, n, o));
    else {
      const r = Ee(e.handler) ? e.handler.bind(n) : t[e.handler];
      Ee(r) && Ie(i, r, e);
    }
}
function Vu(e) {
  const t = e.type, { mixins: n, extends: o } = t, {
    mixins: i,
    optionsCache: r,
    config: { optionMergeStrategies: s }
  } = e.appContext, l = r.get(t);
  let a;
  return l ? a = l : !i.length && !n && !o ? a = t : (a = {}, i.length && i.forEach(
    (u) => Hi(a, u, s, !0)
  ), Hi(a, t, s)), ze(t) && r.set(t, a), a;
}
function Hi(e, t, n, o = !1) {
  const { mixins: i, extends: r } = t;
  r && Hi(e, r, n, !0), i && i.forEach(
    (s) => Hi(e, s, n, !0)
  );
  for (const s in t)
    if (!(o && s === "expose")) {
      const l = Jf[s] || n && n[s];
      e[s] = l ? l(e[s], t[s]) : t[s];
    }
  return e;
}
const Jf = {
  data: Nl,
  props: kl,
  emits: kl,
  // objects
  methods: mo,
  computed: mo,
  // lifecycle
  beforeCreate: pt,
  created: pt,
  beforeMount: pt,
  mounted: pt,
  beforeUpdate: pt,
  updated: pt,
  beforeDestroy: pt,
  beforeUnmount: pt,
  destroyed: pt,
  unmounted: pt,
  activated: pt,
  deactivated: pt,
  errorCaptured: pt,
  serverPrefetch: pt,
  // assets
  components: mo,
  directives: mo,
  // watch
  watch: eh,
  // provide / inject
  provide: Nl,
  inject: Qf
};
function Nl(e, t) {
  return t ? e ? function() {
    return ct(
      Ee(e) ? e.call(this, this) : e,
      Ee(t) ? t.call(this, this) : t
    );
  } : t : e;
}
function Qf(e, t) {
  return mo(is(e), is(t));
}
function is(e) {
  if (be(e)) {
    const t = {};
    for (let n = 0; n < e.length; n++)
      t[e[n]] = e[n];
    return t;
  }
  return e;
}
function pt(e, t) {
  return e ? [...new Set([].concat(e, t))] : t;
}
function mo(e, t) {
  return e ? ct(/* @__PURE__ */ Object.create(null), e, t) : t;
}
function kl(e, t) {
  return e ? be(e) && be(t) ? [.../* @__PURE__ */ new Set([...e, ...t])] : ct(
    /* @__PURE__ */ Object.create(null),
    El(e),
    El(t ?? {})
  ) : t;
}
function eh(e, t) {
  if (!e) return t;
  if (!t) return e;
  const n = ct(/* @__PURE__ */ Object.create(null), e);
  for (const o in t)
    n[o] = pt(e[o], t[o]);
  return n;
}
function Bu() {
  return {
    app: null,
    config: {
      isNativeTag: Ya,
      performance: !1,
      globalProperties: {},
      optionMergeStrategies: {},
      errorHandler: void 0,
      warnHandler: void 0,
      compilerOptions: {}
    },
    mixins: [],
    components: {},
    directives: {},
    provides: /* @__PURE__ */ Object.create(null),
    optionsCache: /* @__PURE__ */ new WeakMap(),
    propsCache: /* @__PURE__ */ new WeakMap(),
    emitsCache: /* @__PURE__ */ new WeakMap()
  };
}
let th = 0;
function nh(e, t) {
  return function(o, i = null) {
    Ee(o) || (o = ct({}, o)), i != null && !ze(i) && (i = null);
    const r = Bu(), s = /* @__PURE__ */ new WeakSet(), l = [];
    let a = !1;
    const u = r.app = {
      _uid: th++,
      _component: o,
      _props: i,
      _container: null,
      _context: r,
      _instance: null,
      version: Dh,
      get config() {
        return r.config;
      },
      set config(c) {
      },
      use(c, ...d) {
        return s.has(c) || (c && Ee(c.install) ? (s.add(c), c.install(u, ...d)) : Ee(c) && (s.add(c), c(u, ...d))), u;
      },
      mixin(c) {
        return r.mixins.includes(c) || r.mixins.push(c), u;
      },
      component(c, d) {
        return d ? (r.components[c] = d, u) : r.components[c];
      },
      directive(c, d) {
        return d ? (r.directives[c] = d, u) : r.directives[c];
      },
      mount(c, d, v) {
        if (!a) {
          const m = u._ceVNode || Pe(o, i);
          return m.appContext = r, v === !0 ? v = "svg" : v === !1 && (v = void 0), e(m, c, v), a = !0, u._container = c, c.__vue_app__ = u, fr(m.component);
        }
      },
      onUnmount(c) {
        l.push(c);
      },
      unmount() {
        a && (Gt(
          l,
          u._instance,
          16
        ), e(null, u._container), delete u._container.__vue_app__);
      },
      provide(c, d) {
        return r.provides[c] = d, u;
      },
      runWithContext(c) {
        const d = qn;
        qn = u;
        try {
          return c();
        } finally {
          qn = d;
        }
      }
    };
    return u;
  };
}
let qn = null;
function On(e, t) {
  if (ut) {
    let n = ut.provides;
    const o = ut.parent && ut.parent.provides;
    o === n && (n = ut.provides = Object.create(o)), n[e] = t;
  }
}
function Ft(e, t, n = !1) {
  const o = xn();
  if (o || qn) {
    let i = qn ? qn._context.provides : o ? o.parent == null || o.ce ? o.vnode.appContext && o.vnode.appContext.provides : o.parent.provides : void 0;
    if (i && e in i)
      return i[e];
    if (arguments.length > 1)
      return n && Ee(t) ? t.call(o && o.proxy) : t;
  }
}
const zu = {}, Hu = () => Object.create(zu), Lu = (e) => Object.getPrototypeOf(e) === zu;
function oh(e, t, n, o = !1) {
  const i = {}, r = Hu();
  e.propsDefaults = /* @__PURE__ */ Object.create(null), Fu(e, t, i, r);
  for (const s in e.propsOptions[0])
    s in i || (i[s] = void 0);
  n ? e.props = o ? i : yf(i) : e.type.props ? e.props = i : e.props = r, e.attrs = r;
}
function ih(e, t, n, o) {
  const {
    props: i,
    attrs: r,
    vnode: { patchFlag: s }
  } = e, l = Oe(i), [a] = e.propsOptions;
  let u = !1;
  if (
    // always force full diff in dev
    // - #1942 if hmr is enabled with sfc component
    // - vite#872 non-sfc component used by sfc component
    (o || s > 0) && !(s & 16)
  ) {
    if (s & 8) {
      const c = e.vnode.dynamicProps;
      for (let d = 0; d < c.length; d++) {
        let v = c[d];
        if (cr(e.emitsOptions, v))
          continue;
        const m = t[v];
        if (a)
          if (De(r, v))
            m !== r[v] && (r[v] = m, u = !0);
          else {
            const T = Tt(v);
            i[T] = rs(
              a,
              l,
              T,
              m,
              e,
              !1
            );
          }
        else
          m !== r[v] && (r[v] = m, u = !0);
      }
    }
  } else {
    Fu(e, t, i, r) && (u = !0);
    let c;
    for (const d in l)
      (!t || // for camelCase
      !De(t, d) && // it's possible the original props was passed in as kebab-case
      // and converted to camelCase (#955)
      ((c = bn(d)) === d || !De(t, c))) && (a ? n && // for camelCase
      (n[d] !== void 0 || // for kebab-case
      n[c] !== void 0) && (i[d] = rs(
        a,
        l,
        d,
        void 0,
        e,
        !0
      )) : delete i[d]);
    if (r !== l)
      for (const d in r)
        (!t || !De(t, d)) && (delete r[d], u = !0);
  }
  u && Jt(e.attrs, "set", "");
}
function Fu(e, t, n, o) {
  const [i, r] = e.propsOptions;
  let s = !1, l;
  if (t)
    for (let a in t) {
      if (bo(a))
        continue;
      const u = t[a];
      let c;
      i && De(i, c = Tt(a)) ? !r || !r.includes(c) ? n[c] = u : (l || (l = {}))[c] = u : cr(e.emitsOptions, a) || (!(a in o) || u !== o[a]) && (o[a] = u, s = !0);
    }
  if (r) {
    const a = Oe(n), u = l || He;
    for (let c = 0; c < r.length; c++) {
      const d = r[c];
      n[d] = rs(
        i,
        a,
        d,
        u[d],
        e,
        !De(u, d)
      );
    }
  }
  return s;
}
function rs(e, t, n, o, i, r) {
  const s = e[n];
  if (s != null) {
    const l = De(s, "default");
    if (l && o === void 0) {
      const a = s.default;
      if (s.type !== Function && !s.skipFactory && Ee(a)) {
        const { propsDefaults: u } = i;
        if (n in u)
          o = u[n];
        else {
          const c = Zo(i);
          o = u[n] = a.call(
            null,
            t
          ), c();
        }
      } else
        o = a;
      i.ce && i.ce._setProp(n, o);
    }
    s[
      0
      /* shouldCast */
    ] && (r && !l ? o = !1 : s[
      1
      /* shouldCastTrue */
    ] && (o === "" || o === bn(n)) && (o = !0));
  }
  return o;
}
const rh = /* @__PURE__ */ new WeakMap();
function Uu(e, t, n = !1) {
  const o = n ? rh : t.propsCache, i = o.get(e);
  if (i)
    return i;
  const r = e.props, s = {}, l = [];
  let a = !1;
  if (!Ee(e)) {
    const c = (d) => {
      a = !0;
      const [v, m] = Uu(d, t, !0);
      ct(s, v), m && l.push(...m);
    };
    !n && t.mixins.length && t.mixins.forEach(c), e.extends && c(e.extends), e.mixins && e.mixins.forEach(c);
  }
  if (!r && !a)
    return ze(e) && o.set(e, Wn), Wn;
  if (be(r))
    for (let c = 0; c < r.length; c++) {
      const d = Tt(r[c]);
      Tl(d) && (s[d] = He);
    }
  else if (r)
    for (const c in r) {
      const d = Tt(c);
      if (Tl(d)) {
        const v = r[c], m = s[d] = be(v) || Ee(v) ? { type: v } : ct({}, v), T = m.type;
        let N = !1, I = !0;
        if (be(T))
          for (let P = 0; P < T.length; ++P) {
            const z = T[P], E = Ee(z) && z.name;
            if (E === "Boolean") {
              N = !0;
              break;
            } else E === "String" && (I = !1);
          }
        else
          N = Ee(T) && T.name === "Boolean";
        m[
          0
          /* shouldCast */
        ] = N, m[
          1
          /* shouldCastTrue */
        ] = I, (N || De(m, "default")) && l.push(d);
      }
    }
  const u = [s, l];
  return ze(e) && o.set(e, u), u;
}
function Tl(e) {
  return e[0] !== "$" && !bo(e);
}
const Bs = (e) => e === "_" || e === "_ctx" || e === "$stable", zs = (e) => be(e) ? e.map(Bt) : [Bt(e)], sh = (e, t, n) => {
  if (t._n)
    return t;
  const o = wt((...i) => zs(t(...i)), n);
  return o._c = !1, o;
}, Gu = (e, t, n) => {
  const o = e._ctx;
  for (const i in e) {
    if (Bs(i)) continue;
    const r = e[i];
    if (Ee(r))
      t[i] = sh(i, r, o);
    else if (r != null) {
      const s = zs(r);
      t[i] = () => s;
    }
  }
}, Yu = (e, t) => {
  const n = zs(t);
  e.slots.default = () => n;
}, Wu = (e, t, n) => {
  for (const o in t)
    (n || !Bs(o)) && (e[o] = t[o]);
}, lh = (e, t, n) => {
  const o = e.slots = Hu();
  if (e.vnode.shapeFlag & 32) {
    const i = t._;
    i ? (Wu(o, t, n), n && ja(o, "_", i, !0)) : Gu(t, o);
  } else t && Yu(e, t);
}, ah = (e, t, n) => {
  const { vnode: o, slots: i } = e;
  let r = !0, s = He;
  if (o.shapeFlag & 32) {
    const l = t._;
    l ? n && l === 1 ? r = !1 : Wu(i, t, n) : (r = !t.$stable, Gu(t, i)), s = t;
  } else t && (Yu(e, t), s = { default: 1 });
  if (r)
    for (const l in i)
      !Bs(l) && s[l] == null && delete i[l];
}, gt = Sh;
function uh(e) {
  return ch(e);
}
function ch(e, t) {
  const n = or();
  n.__VUE__ = !0;
  const {
    insert: o,
    remove: i,
    patchProp: r,
    createElement: s,
    createText: l,
    createComment: a,
    setText: u,
    setElementText: c,
    parentNode: d,
    nextSibling: v,
    setScopeId: m = Lt,
    insertStaticContent: T
  } = e, N = (y, S, f, h = null, g = null, w = null, b = void 0, V = null, B = !!S.dynamicChildren) => {
    if (y === S)
      return;
    y && !po(y, S) && (h = he(y), fe(y, g, w, !0), y = null), S.patchFlag === -2 && (B = !1, S.dynamicChildren = null);
    const { type: D, ref: U, shapeFlag: F } = S;
    switch (D) {
      case dr:
        I(y, S, f, h);
        break;
      case an:
        P(y, S, f, h);
        break;
      case Ci:
        y == null && z(S, f, h, b);
        break;
      case ge:
        A(
          y,
          S,
          f,
          h,
          g,
          w,
          b,
          V,
          B
        );
        break;
      default:
        F & 1 ? Y(
          y,
          S,
          f,
          h,
          g,
          w,
          b,
          V,
          B
        ) : F & 6 ? ae(
          y,
          S,
          f,
          h,
          g,
          w,
          b,
          V,
          B
        ) : (F & 64 || F & 128) && D.process(
          y,
          S,
          f,
          h,
          g,
          w,
          b,
          V,
          B,
          we
        );
    }
    U != null && g ? No(U, y && y.ref, w, S || y, !S) : U == null && y && y.ref != null && No(y.ref, null, w, y, !0);
  }, I = (y, S, f, h) => {
    if (y == null)
      o(
        S.el = l(S.children),
        f,
        h
      );
    else {
      const g = S.el = y.el;
      S.children !== y.children && u(g, S.children);
    }
  }, P = (y, S, f, h) => {
    y == null ? o(
      S.el = a(S.children || ""),
      f,
      h
    ) : S.el = y.el;
  }, z = (y, S, f, h) => {
    [y.el, y.anchor] = T(
      y.children,
      S,
      f,
      h,
      y.el,
      y.anchor
    );
  }, E = ({ el: y, anchor: S }, f, h) => {
    let g;
    for (; y && y !== S; )
      g = v(y), o(y, f, h), y = g;
    o(S, f, h);
  }, k = ({ el: y, anchor: S }) => {
    let f;
    for (; y && y !== S; )
      f = v(y), i(y), y = f;
    i(S);
  }, Y = (y, S, f, h, g, w, b, V, B) => {
    if (S.type === "svg" ? b = "svg" : S.type === "math" && (b = "mathml"), y == null)
      q(
        S,
        f,
        h,
        g,
        w,
        b,
        V,
        B
      );
    else {
      const D = y.el && y.el._isVueCE ? y.el : null;
      try {
        D && D._beginPatch(), se(
          y,
          S,
          g,
          w,
          b,
          V,
          B
        );
      } finally {
        D && D._endPatch();
      }
    }
  }, q = (y, S, f, h, g, w, b, V) => {
    let B, D;
    const { props: U, shapeFlag: F, transition: X, dirs: K } = y;
    if (B = y.el = s(
      y.type,
      w,
      U && U.is,
      U
    ), F & 8 ? c(B, y.children) : F & 16 && Z(
      y.children,
      B,
      null,
      h,
      g,
      Rr(y, w),
      b,
      V
    ), K && En(y, null, h, "created"), J(B, y, y.scopeId, b, h), U) {
      for (const Ne in U)
        Ne !== "value" && !bo(Ne) && r(B, Ne, null, U[Ne], w, h);
      "value" in U && r(B, "value", null, U.value, w), (D = U.onVnodeBeforeMount) && Dt(D, h, y);
    }
    K && En(y, null, h, "beforeMount");
    const pe = dh(g, X);
    pe && X.beforeEnter(B), o(B, S, f), ((D = U && U.onVnodeMounted) || pe || K) && gt(() => {
      D && Dt(D, h, y), pe && X.enter(B), K && En(y, null, h, "mounted");
    }, g);
  }, J = (y, S, f, h, g) => {
    if (f && m(y, f), h)
      for (let w = 0; w < h.length; w++)
        m(y, h[w]);
    if (g) {
      let w = g.subTree;
      if (S === w || qu(w.type) && (w.ssContent === S || w.ssFallback === S)) {
        const b = g.vnode;
        J(
          y,
          b,
          b.scopeId,
          b.slotScopeIds,
          g.parent
        );
      }
    }
  }, Z = (y, S, f, h, g, w, b, V, B = 0) => {
    for (let D = B; D < y.length; D++) {
      const U = y[D] = V ? pn(y[D]) : Bt(y[D]);
      N(
        null,
        U,
        S,
        f,
        h,
        g,
        w,
        b,
        V
      );
    }
  }, se = (y, S, f, h, g, w, b) => {
    const V = S.el = y.el;
    let { patchFlag: B, dynamicChildren: D, dirs: U } = S;
    B |= y.patchFlag & 16;
    const F = y.props || He, X = S.props || He;
    let K;
    if (f && Cn(f, !1), (K = X.onVnodeBeforeUpdate) && Dt(K, f, S, y), U && En(S, y, f, "beforeUpdate"), f && Cn(f, !0), (F.innerHTML && X.innerHTML == null || F.textContent && X.textContent == null) && c(V, ""), D ? ee(
      y.dynamicChildren,
      D,
      V,
      f,
      h,
      Rr(S, g),
      w
    ) : b || L(
      y,
      S,
      V,
      null,
      f,
      h,
      Rr(S, g),
      w,
      !1
    ), B > 0) {
      if (B & 16)
        j(V, F, X, f, g);
      else if (B & 2 && F.class !== X.class && r(V, "class", null, X.class, g), B & 4 && r(V, "style", F.style, X.style, g), B & 8) {
        const pe = S.dynamicProps;
        for (let Ne = 0; Ne < pe.length; Ne++) {
          const $e = pe[Ne], Ye = F[$e], re = X[$e];
          (re !== Ye || $e === "value") && r(V, $e, Ye, re, g, f);
        }
      }
      B & 1 && y.children !== S.children && c(V, S.children);
    } else !b && D == null && j(V, F, X, f, g);
    ((K = X.onVnodeUpdated) || U) && gt(() => {
      K && Dt(K, f, S, y), U && En(S, y, f, "updated");
    }, h);
  }, ee = (y, S, f, h, g, w, b) => {
    for (let V = 0; V < S.length; V++) {
      const B = y[V], D = S[V], U = (
        // oldVNode may be an errored async setup() component inside Suspense
        // which will not have a mounted element
        B.el && // - In the case of a Fragment, we need to provide the actual parent
        // of the Fragment itself so it can move its children.
        (B.type === ge || // - In the case of different nodes, there is going to be a replacement
        // which also requires the correct parent container
        !po(B, D) || // - In the case of a component, it could contain anything.
        B.shapeFlag & 198) ? d(B.el) : (
          // In other cases, the parent container is not actually used so we
          // just pass the block element here to avoid a DOM parentNode call.
          f
        )
      );
      N(
        B,
        D,
        U,
        null,
        h,
        g,
        w,
        b,
        !0
      );
    }
  }, j = (y, S, f, h, g) => {
    if (S !== f) {
      if (S !== He)
        for (const w in S)
          !bo(w) && !(w in f) && r(
            y,
            w,
            S[w],
            null,
            g,
            h
          );
      for (const w in f) {
        if (bo(w)) continue;
        const b = f[w], V = S[w];
        b !== V && w !== "value" && r(y, w, V, b, g, h);
      }
      "value" in f && r(y, "value", S.value, f.value, g);
    }
  }, A = (y, S, f, h, g, w, b, V, B) => {
    const D = S.el = y ? y.el : l(""), U = S.anchor = y ? y.anchor : l("");
    let { patchFlag: F, dynamicChildren: X, slotScopeIds: K } = S;
    K && (V = V ? V.concat(K) : K), y == null ? (o(D, f, h), o(U, f, h), Z(
      // #10007
      // such fragment like `<></>` will be compiled into
      // a fragment which doesn't have a children.
      // In this case fallback to an empty array
      S.children || [],
      f,
      U,
      g,
      w,
      b,
      V,
      B
    )) : F > 0 && F & 64 && X && // #2715 the previous fragment could've been a BAILed one as a result
    // of renderSlot() with no valid children
    y.dynamicChildren ? (ee(
      y.dynamicChildren,
      X,
      f,
      g,
      w,
      b,
      V
    ), // #2080 if the stable fragment has a key, it's a <template v-for> that may
    //  get moved around. Make sure all root level vnodes inherit el.
    // #2134 or if it's a component root, it may also get moved around
    // as the component is being moved.
    (S.key != null || g && S === g.subTree) && Hs(
      y,
      S,
      !0
      /* shallow */
    )) : L(
      y,
      S,
      f,
      U,
      g,
      w,
      b,
      V,
      B
    );
  }, ae = (y, S, f, h, g, w, b, V, B) => {
    S.slotScopeIds = V, y == null ? S.shapeFlag & 512 ? g.ctx.activate(
      S,
      f,
      h,
      b,
      B
    ) : M(
      S,
      f,
      h,
      g,
      w,
      b,
      B
    ) : G(y, S, B);
  }, M = (y, S, f, h, g, w, b) => {
    const V = y.component = Th(
      y,
      h,
      g
    );
    if (ku(y) && (V.ctx.renderer = we), Mh(V, !1, b), V.asyncDep) {
      if (g && g.registerDep(V, O, b), !y.el) {
        const B = V.subTree = Pe(an);
        P(null, B, S, f), y.placeholder = B.el;
      }
    } else
      O(
        V,
        y,
        S,
        f,
        g,
        w,
        b
      );
  }, G = (y, S, f) => {
    const h = S.component = y.component;
    if (bh(y, S, f))
      if (h.asyncDep && !h.asyncResolved) {
        H(h, S, f);
        return;
      } else
        h.next = S, h.update();
    else
      S.el = y.el, h.vnode = S;
  }, O = (y, S, f, h, g, w, b) => {
    const V = () => {
      if (y.isMounted) {
        let { next: F, bu: X, u: K, parent: pe, vnode: Ne } = y;
        {
          const St = Ku(y);
          if (St) {
            F && (F.el = Ne.el, H(y, F, b)), St.asyncDep.then(() => {
              y.isUnmounted || V();
            });
            return;
          }
        }
        let $e = F, Ye;
        Cn(y, !1), F ? (F.el = Ne.el, H(y, F, b)) : F = Ne, X && xi(X), (Ye = F.props && F.props.onVnodeBeforeUpdate) && Dt(Ye, pe, F, Ne), Cn(y, !0);
        const re = Il(y), xt = y.subTree;
        y.subTree = re, N(
          xt,
          re,
          // parent may have changed if it's in a teleport
          d(xt.el),
          // anchor may have changed if it's in a fragment
          he(xt),
          y,
          g,
          w
        ), F.el = re.el, $e === null && xh(y, re.el), K && gt(K, g), (Ye = F.props && F.props.onVnodeUpdated) && gt(
          () => Dt(Ye, pe, F, Ne),
          g
        );
      } else {
        let F;
        const { el: X, props: K } = S, { bm: pe, m: Ne, parent: $e, root: Ye, type: re } = y, xt = Zn(S);
        Cn(y, !1), pe && xi(pe), !xt && (F = K && K.onVnodeBeforeMount) && Dt(F, $e, S), Cn(y, !0);
        {
          Ye.ce && // @ts-expect-error _def is private
          Ye.ce._def.shadowRoot !== !1 && Ye.ce._injectChildStyle(re);
          const St = y.subTree = Il(y);
          N(
            null,
            St,
            f,
            h,
            y,
            g,
            w
          ), S.el = St.el;
        }
        if (Ne && gt(Ne, g), !xt && (F = K && K.onVnodeMounted)) {
          const St = S;
          gt(
            () => Dt(F, $e, St),
            g
          );
        }
        (S.shapeFlag & 256 || $e && Zn($e.vnode) && $e.vnode.shapeFlag & 256) && y.a && gt(y.a, g), y.isMounted = !0, S = f = h = null;
      }
    };
    y.scope.on();
    const B = y.effect = new tu(V);
    y.scope.off();
    const D = y.update = B.run.bind(B), U = y.job = B.runIfDirty.bind(B);
    U.i = y, U.id = y.uid, B.scheduler = () => Ds(U), Cn(y, !0), D();
  }, H = (y, S, f) => {
    S.component = y;
    const h = y.vnode.props;
    y.vnode = S, y.next = null, ih(y, S.props, h, f), ah(y, S.children, f), sn(), yl(y), ln();
  }, L = (y, S, f, h, g, w, b, V, B = !1) => {
    const D = y && y.children, U = y ? y.shapeFlag : 0, F = S.children, { patchFlag: X, shapeFlag: K } = S;
    if (X > 0) {
      if (X & 128) {
        ne(
          D,
          F,
          f,
          h,
          g,
          w,
          b,
          V,
          B
        );
        return;
      } else if (X & 256) {
        Q(
          D,
          F,
          f,
          h,
          g,
          w,
          b,
          V,
          B
        );
        return;
      }
    }
    K & 8 ? (U & 16 && ie(D, g, w), F !== D && c(f, F)) : U & 16 ? K & 16 ? ne(
      D,
      F,
      f,
      h,
      g,
      w,
      b,
      V,
      B
    ) : ie(D, g, w, !0) : (U & 8 && c(f, ""), K & 16 && Z(
      F,
      f,
      h,
      g,
      w,
      b,
      V,
      B
    ));
  }, Q = (y, S, f, h, g, w, b, V, B) => {
    y = y || Wn, S = S || Wn;
    const D = y.length, U = S.length, F = Math.min(D, U);
    let X;
    for (X = 0; X < F; X++) {
      const K = S[X] = B ? pn(S[X]) : Bt(S[X]);
      N(
        y[X],
        K,
        f,
        null,
        g,
        w,
        b,
        V,
        B
      );
    }
    D > U ? ie(
      y,
      g,
      w,
      !0,
      !1,
      F
    ) : Z(
      S,
      f,
      h,
      g,
      w,
      b,
      V,
      B,
      F
    );
  }, ne = (y, S, f, h, g, w, b, V, B) => {
    let D = 0;
    const U = S.length;
    let F = y.length - 1, X = U - 1;
    for (; D <= F && D <= X; ) {
      const K = y[D], pe = S[D] = B ? pn(S[D]) : Bt(S[D]);
      if (po(K, pe))
        N(
          K,
          pe,
          f,
          null,
          g,
          w,
          b,
          V,
          B
        );
      else
        break;
      D++;
    }
    for (; D <= F && D <= X; ) {
      const K = y[F], pe = S[X] = B ? pn(S[X]) : Bt(S[X]);
      if (po(K, pe))
        N(
          K,
          pe,
          f,
          null,
          g,
          w,
          b,
          V,
          B
        );
      else
        break;
      F--, X--;
    }
    if (D > F) {
      if (D <= X) {
        const K = X + 1, pe = K < U ? S[K].el : h;
        for (; D <= X; )
          N(
            null,
            S[D] = B ? pn(S[D]) : Bt(S[D]),
            f,
            pe,
            g,
            w,
            b,
            V,
            B
          ), D++;
      }
    } else if (D > X)
      for (; D <= F; )
        fe(y[D], g, w, !0), D++;
    else {
      const K = D, pe = D, Ne = /* @__PURE__ */ new Map();
      for (D = pe; D <= X; D++) {
        const ft = S[D] = B ? pn(S[D]) : Bt(S[D]);
        ft.key != null && Ne.set(ft.key, D);
      }
      let $e, Ye = 0;
      const re = X - pe + 1;
      let xt = !1, St = 0;
      const Sn = new Array(re);
      for (D = 0; D < re; D++) Sn[D] = 0;
      for (D = K; D <= F; D++) {
        const ft = y[D];
        if (Ye >= re) {
          fe(ft, g, w, !0);
          continue;
        }
        let Et;
        if (ft.key != null)
          Et = Ne.get(ft.key);
        else
          for ($e = pe; $e <= X; $e++)
            if (Sn[$e - pe] === 0 && po(ft, S[$e])) {
              Et = $e;
              break;
            }
        Et === void 0 ? fe(ft, g, w, !0) : (Sn[Et - pe] = D + 1, Et >= St ? St = Et : xt = !0, N(
          ft,
          S[Et],
          f,
          null,
          g,
          w,
          b,
          V,
          B
        ), Ye++);
      }
      const dt = xt ? fh(Sn) : Wn;
      for ($e = dt.length - 1, D = re - 1; D >= 0; D--) {
        const ft = pe + D, Et = S[ft], ti = S[ft + 1], ni = ft + 1 < U ? (
          // #13559, fallback to el placeholder for unresolved async component
          ti.el || ti.placeholder
        ) : h;
        Sn[D] === 0 ? N(
          null,
          Et,
          f,
          ni,
          g,
          w,
          b,
          V,
          B
        ) : xt && ($e < 0 || D !== dt[$e] ? le(Et, f, ni, 2) : $e--);
      }
    }
  }, le = (y, S, f, h, g = null) => {
    const { el: w, type: b, transition: V, children: B, shapeFlag: D } = y;
    if (D & 6) {
      le(y.component.subTree, S, f, h);
      return;
    }
    if (D & 128) {
      y.suspense.move(S, f, h);
      return;
    }
    if (D & 64) {
      b.move(y, S, f, we);
      return;
    }
    if (b === ge) {
      o(w, S, f);
      for (let F = 0; F < B.length; F++)
        le(B[F], S, f, h);
      o(y.anchor, S, f);
      return;
    }
    if (b === Ci) {
      E(y, S, f);
      return;
    }
    if (h !== 2 && D & 1 && V)
      if (h === 0)
        V.beforeEnter(w), o(w, S, f), gt(() => V.enter(w), g);
      else {
        const { leave: F, delayLeave: X, afterLeave: K } = V, pe = () => {
          y.ctx.isUnmounted ? i(w) : o(w, S, f);
        }, Ne = () => {
          w._isLeaving && w[Rf](
            !0
            /* cancelled */
          ), F(w, () => {
            pe(), K && K();
          });
        };
        X ? X(w, pe, Ne) : Ne();
      }
    else
      o(w, S, f);
  }, fe = (y, S, f, h = !1, g = !1) => {
    const {
      type: w,
      props: b,
      ref: V,
      children: B,
      dynamicChildren: D,
      shapeFlag: U,
      patchFlag: F,
      dirs: X,
      cacheIndex: K
    } = y;
    if (F === -2 && (g = !1), V != null && (sn(), No(V, null, f, y, !0), ln()), K != null && (S.renderCache[K] = void 0), U & 256) {
      S.ctx.deactivate(y);
      return;
    }
    const pe = U & 1 && X, Ne = !Zn(y);
    let $e;
    if (Ne && ($e = b && b.onVnodeBeforeUnmount) && Dt($e, S, y), U & 6)
      oe(y.component, f, h);
    else {
      if (U & 128) {
        y.suspense.unmount(f, h);
        return;
      }
      pe && En(y, null, S, "beforeUnmount"), U & 64 ? y.type.remove(
        y,
        S,
        f,
        we,
        h
      ) : D && // #5154
      // when v-once is used inside a block, setBlockTracking(-1) marks the
      // parent block with hasOnce: true
      // so that it doesn't take the fast path during unmount - otherwise
      // components nested in v-once are never unmounted.
      !D.hasOnce && // #1153: fast path should not be taken for non-stable (v-for) fragments
      (w !== ge || F > 0 && F & 64) ? ie(
        D,
        S,
        f,
        !1,
        !0
      ) : (w === ge && F & 384 || !g && U & 16) && ie(B, S, f), h && xe(y);
    }
    (Ne && ($e = b && b.onVnodeUnmounted) || pe) && gt(() => {
      $e && Dt($e, S, y), pe && En(y, null, S, "unmounted");
    }, f);
  }, xe = (y) => {
    const { type: S, el: f, anchor: h, transition: g } = y;
    if (S === ge) {
      Se(f, h);
      return;
    }
    if (S === Ci) {
      k(y);
      return;
    }
    const w = () => {
      i(f), g && !g.persisted && g.afterLeave && g.afterLeave();
    };
    if (y.shapeFlag & 1 && g && !g.persisted) {
      const { leave: b, delayLeave: V } = g, B = () => b(f, w);
      V ? V(y.el, w, B) : B();
    } else
      w();
  }, Se = (y, S) => {
    let f;
    for (; y !== S; )
      f = v(y), i(y), y = f;
    i(S);
  }, oe = (y, S, f) => {
    const { bum: h, scope: g, job: w, subTree: b, um: V, m: B, a: D } = y;
    Ml(B), Ml(D), h && xi(h), g.stop(), w && (w.flags |= 8, fe(b, y, S, f)), V && gt(V, S), gt(() => {
      y.isUnmounted = !0;
    }, S);
  }, ie = (y, S, f, h = !1, g = !1, w = 0) => {
    for (let b = w; b < y.length; b++)
      fe(y[b], S, f, h, g);
  }, he = (y) => {
    if (y.shapeFlag & 6)
      return he(y.component.subTree);
    if (y.shapeFlag & 128)
      return y.suspense.next();
    const S = v(y.anchor || y.el), f = S && S[Su];
    return f ? v(f) : S;
  };
  let Ce = !1;
  const ke = (y, S, f) => {
    y == null ? S._vnode && fe(S._vnode, null, null, !0) : N(
      S._vnode || null,
      y,
      S,
      null,
      null,
      null,
      f
    ), S._vnode = y, Ce || (Ce = !0, yl(), wu(), Ce = !1);
  }, we = {
    p: N,
    um: fe,
    m: le,
    r: xe,
    mt: M,
    mc: Z,
    pc: L,
    pbc: ee,
    n: he,
    o: e
  };
  return {
    render: ke,
    hydrate: void 0,
    createApp: nh(ke)
  };
}
function Rr({ type: e, props: t }, n) {
  return n === "svg" && e === "foreignObject" || n === "mathml" && e === "annotation-xml" && t && t.encoding && t.encoding.includes("html") ? void 0 : n;
}
function Cn({ effect: e, job: t }, n) {
  n ? (e.flags |= 32, t.flags |= 4) : (e.flags &= -33, t.flags &= -5);
}
function dh(e, t) {
  return (!e || e && !e.pendingBranch) && t && !t.persisted;
}
function Hs(e, t, n = !1) {
  const o = e.children, i = t.children;
  if (be(o) && be(i))
    for (let r = 0; r < o.length; r++) {
      const s = o[r];
      let l = i[r];
      l.shapeFlag & 1 && !l.dynamicChildren && ((l.patchFlag <= 0 || l.patchFlag === 32) && (l = i[r] = pn(i[r]), l.el = s.el), !n && l.patchFlag !== -2 && Hs(s, l)), l.type === dr && // avoid cached text nodes retaining detached dom nodes
      l.patchFlag !== -1 && (l.el = s.el), l.type === an && !l.el && (l.el = s.el);
    }
}
function fh(e) {
  const t = e.slice(), n = [0];
  let o, i, r, s, l;
  const a = e.length;
  for (o = 0; o < a; o++) {
    const u = e[o];
    if (u !== 0) {
      if (i = n[n.length - 1], e[i] < u) {
        t[o] = i, n.push(o);
        continue;
      }
      for (r = 0, s = n.length - 1; r < s; )
        l = r + s >> 1, e[n[l]] < u ? r = l + 1 : s = l;
      u < e[n[r]] && (r > 0 && (t[o] = n[r - 1]), n[r] = o);
    }
  }
  for (r = n.length, s = n[r - 1]; r-- > 0; )
    n[r] = s, s = t[s];
  return n;
}
function Ku(e) {
  const t = e.subTree.component;
  if (t)
    return t.asyncDep && !t.asyncResolved ? t : Ku(t);
}
function Ml(e) {
  if (e)
    for (let t = 0; t < e.length; t++)
      e[t].flags |= 8;
}
const hh = /* @__PURE__ */ Symbol.for("v-scx"), ph = () => Ft(hh);
function Ie(e, t, n) {
  return Xu(e, t, n);
}
function Xu(e, t, n = He) {
  const { immediate: o, deep: i, flush: r, once: s } = n, l = ct({}, n), a = t && o || !t && r !== "post";
  let u;
  if (Ro) {
    if (r === "sync") {
      const m = ph();
      u = m.__watcherHandles || (m.__watcherHandles = []);
    } else if (!a) {
      const m = () => {
      };
      return m.stop = Lt, m.resume = Lt, m.pause = Lt, m;
    }
  }
  const c = ut;
  l.call = (m, T, N) => Gt(m, c, T, N);
  let d = !1;
  r === "post" ? l.scheduler = (m) => {
    gt(m, c && c.suspense);
  } : r !== "sync" && (d = !0, l.scheduler = (m, T) => {
    T ? m() : Ds(m);
  }), l.augmentJob = (m) => {
    t && (m.flags |= 4), d && (m.flags |= 2, c && (m.id = c.uid, m.i = c));
  };
  const v = Mf(e, t, l);
  return Ro && (u ? u.push(v) : a && v()), v;
}
function gh(e, t, n) {
  const o = this.proxy, i = Ke(e) ? e.includes(".") ? ju(o, e) : () => o[e] : e.bind(o, o);
  let r;
  Ee(t) ? r = t : (r = t.handler, n = t);
  const s = Zo(this), l = Xu(i, r.bind(o), n);
  return s(), l;
}
function ju(e, t) {
  const n = t.split(".");
  return () => {
    let o = e;
    for (let i = 0; i < n.length && o; i++)
      o = o[n[i]];
    return o;
  };
}
const vh = (e, t) => t === "modelValue" || t === "model-value" ? e.modelModifiers : e[`${t}Modifiers`] || e[`${Tt(t)}Modifiers`] || e[`${bn(t)}Modifiers`];
function mh(e, t, ...n) {
  if (e.isUnmounted) return;
  const o = e.vnode.props || He;
  let i = n;
  const r = t.startsWith("update:"), s = r && vh(o, t.slice(7));
  s && (s.trim && (i = n.map((c) => Ke(c) ? c.trim() : c)), s.number && (i = n.map(nr)));
  let l, a = o[l = Ir(t)] || // also try camelCase event handler (#2249)
  o[l = Ir(Tt(t))];
  !a && r && (a = o[l = Ir(bn(t))]), a && Gt(
    a,
    e,
    6,
    i
  );
  const u = o[l + "Once"];
  if (u) {
    if (!e.emitted)
      e.emitted = {};
    else if (e.emitted[l])
      return;
    e.emitted[l] = !0, Gt(
      u,
      e,
      6,
      i
    );
  }
}
const yh = /* @__PURE__ */ new WeakMap();
function Zu(e, t, n = !1) {
  const o = n ? yh : t.emitsCache, i = o.get(e);
  if (i !== void 0)
    return i;
  const r = e.emits;
  let s = {}, l = !1;
  if (!Ee(e)) {
    const a = (u) => {
      const c = Zu(u, t, !0);
      c && (l = !0, ct(s, c));
    };
    !n && t.mixins.length && t.mixins.forEach(a), e.extends && a(e.extends), e.mixins && e.mixins.forEach(a);
  }
  return !r && !l ? (ze(e) && o.set(e, null), null) : (be(r) ? r.forEach((a) => s[a] = null) : ct(s, r), ze(e) && o.set(e, s), s);
}
function cr(e, t) {
  return !e || !Qi(t) ? !1 : (t = t.slice(2).replace(/Once$/, ""), De(e, t[0].toLowerCase() + t.slice(1)) || De(e, bn(t)) || De(e, t));
}
function Il(e) {
  const {
    type: t,
    vnode: n,
    proxy: o,
    withProxy: i,
    propsOptions: [r],
    slots: s,
    attrs: l,
    emit: a,
    render: u,
    renderCache: c,
    props: d,
    data: v,
    setupState: m,
    ctx: T,
    inheritAttrs: N
  } = e, I = Bi(e);
  let P, z;
  try {
    if (n.shapeFlag & 4) {
      const k = i || o, Y = k;
      P = Bt(
        u.call(
          Y,
          k,
          c,
          d,
          m,
          v,
          T
        )
      ), z = l;
    } else {
      const k = t;
      P = Bt(
        k.length > 1 ? k(
          d,
          { attrs: l, slots: s, emit: a }
        ) : k(
          d,
          null
        )
      ), z = t.props ? l : _h(l);
    }
  } catch (k) {
    To.length = 0, lr(k, e, 1), P = Pe(an);
  }
  let E = P;
  if (z && N !== !1) {
    const k = Object.keys(z), { shapeFlag: Y } = E;
    k.length && Y & 7 && (r && k.some(Es) && (z = wh(
      z,
      r
    )), E = no(E, z, !1, !0));
  }
  return n.dirs && (E = no(E, null, !1, !0), E.dirs = E.dirs ? E.dirs.concat(n.dirs) : n.dirs), n.transition && Rs(E, n.transition), P = E, Bi(I), P;
}
const _h = (e) => {
  let t;
  for (const n in e)
    (n === "class" || n === "style" || Qi(n)) && ((t || (t = {}))[n] = e[n]);
  return t;
}, wh = (e, t) => {
  const n = {};
  for (const o in e)
    (!Es(o) || !(o.slice(9) in t)) && (n[o] = e[o]);
  return n;
};
function bh(e, t, n) {
  const { props: o, children: i, component: r } = e, { props: s, children: l, patchFlag: a } = t, u = r.emitsOptions;
  if (t.dirs || t.transition)
    return !0;
  if (n && a >= 0) {
    if (a & 1024)
      return !0;
    if (a & 16)
      return o ? $l(o, s, u) : !!s;
    if (a & 8) {
      const c = t.dynamicProps;
      for (let d = 0; d < c.length; d++) {
        const v = c[d];
        if (s[v] !== o[v] && !cr(u, v))
          return !0;
      }
    }
  } else
    return (i || l) && (!l || !l.$stable) ? !0 : o === s ? !1 : o ? s ? $l(o, s, u) : !0 : !!s;
  return !1;
}
function $l(e, t, n) {
  const o = Object.keys(t);
  if (o.length !== Object.keys(e).length)
    return !0;
  for (let i = 0; i < o.length; i++) {
    const r = o[i];
    if (t[r] !== e[r] && !cr(n, r))
      return !0;
  }
  return !1;
}
function xh({ vnode: e, parent: t }, n) {
  for (; t; ) {
    const o = t.subTree;
    if (o.suspense && o.suspense.activeBranch === e && (o.el = e.el), o === e)
      (e = t.vnode).el = n, t = t.parent;
    else
      break;
  }
}
const qu = (e) => e.__isSuspense;
function Sh(e, t) {
  t && t.pendingBranch ? be(e) ? t.effects.push(...e) : t.effects.push(e) : Pf(e);
}
const ge = /* @__PURE__ */ Symbol.for("v-fgt"), dr = /* @__PURE__ */ Symbol.for("v-txt"), an = /* @__PURE__ */ Symbol.for("v-cmt"), Ci = /* @__PURE__ */ Symbol.for("v-stc"), To = [];
let yt = null;
function $(e = !1) {
  To.push(yt = e ? null : []);
}
function Eh() {
  To.pop(), yt = To[To.length - 1] || null;
}
let to = 1;
function Li(e, t = !1) {
  to += e, e < 0 && yt && t && (yt.hasOnce = !0);
}
function Ju(e) {
  return e.dynamicChildren = to > 0 ? yt || Wn : null, Eh(), to > 0 && yt && yt.push(e), e;
}
function R(e, t, n, o, i, r) {
  return Ju(
    x(
      e,
      t,
      n,
      o,
      i,
      r,
      !0
    )
  );
}
function Xe(e, t, n, o, i) {
  return Ju(
    Pe(
      e,
      t,
      n,
      o,
      i,
      !0
    )
  );
}
function Do(e) {
  return e ? e.__v_isVNode === !0 : !1;
}
function po(e, t) {
  return e.type === t.type && e.key === t.key;
}
const Qu = ({ key: e }) => e ?? null, Ni = ({
  ref: e,
  ref_key: t,
  ref_for: n
}) => (typeof e == "number" && (e = "" + e), e != null ? Ke(e) || qe(e) || Ee(e) ? { i: ot, r: e, k: t, f: !!n } : e : null);
function x(e, t = null, n = null, o = 0, i = null, r = e === ge ? 0 : 1, s = !1, l = !1) {
  const a = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e,
    props: t,
    key: t && Qu(t),
    ref: t && Ni(t),
    scopeId: xu,
    slotScopeIds: null,
    children: n,
    component: null,
    suspense: null,
    ssContent: null,
    ssFallback: null,
    dirs: null,
    transition: null,
    el: null,
    anchor: null,
    target: null,
    targetStart: null,
    targetAnchor: null,
    staticCount: 0,
    shapeFlag: r,
    patchFlag: o,
    dynamicProps: i,
    dynamicChildren: null,
    appContext: null,
    ctx: ot
  };
  return l ? (Ls(a, n), r & 128 && e.normalize(a)) : n && (a.shapeFlag |= Ke(n) ? 8 : 16), to > 0 && // avoid a block node from tracking itself
  !s && // has current parent block
  yt && // presence of a patch flag indicates this node needs patching on updates.
  // component nodes also should always be patched, because even if the
  // component doesn't need to update, it needs to persist the instance on to
  // the next vnode so that it can be properly unmounted later.
  (a.patchFlag > 0 || r & 6) && // the EVENTS flag is only for hydration and if it is the only flag, the
  // vnode should not be considered dynamic due to handler caching.
  a.patchFlag !== 32 && yt.push(a), a;
}
const Pe = Ch;
function Ch(e, t = null, n = null, o = 0, i = null, r = !1) {
  if ((!e || e === Pu) && (e = an), Do(e)) {
    const l = no(
      e,
      t,
      !0
      /* mergeRef: true */
    );
    return n && Ls(l, n), to > 0 && !r && yt && (l.shapeFlag & 6 ? yt[yt.indexOf(e)] = l : yt.push(l)), l.patchFlag = -2, l;
  }
  if (Ah(e) && (e = e.__vccOpts), t) {
    t = ss(t);
    let { class: l, style: a } = t;
    l && !Ke(l) && (t.class = Ze(l)), ze(a) && (Os(a) && !be(a) && (a = ct({}, a)), t.style = it(a));
  }
  const s = Ke(e) ? 1 : qu(e) ? 128 : Af(e) ? 64 : ze(e) ? 4 : Ee(e) ? 2 : 0;
  return x(
    e,
    t,
    n,
    o,
    i,
    s,
    r,
    !0
  );
}
function ss(e) {
  return e ? Os(e) || Lu(e) ? ct({}, e) : e : null;
}
function no(e, t, n = !1, o = !1) {
  const { props: i, ref: r, patchFlag: s, children: l, transition: a } = e, u = t ? Fs(i || {}, t) : i, c = {
    __v_isVNode: !0,
    __v_skip: !0,
    type: e.type,
    props: u,
    key: u && Qu(u),
    ref: t && t.ref ? (
      // #2078 in the case of <component :is="vnode" ref="extra"/>
      // if the vnode itself already has a ref, cloneVNode will need to merge
      // the refs so the single vnode can be set on multiple refs
      n && r ? be(r) ? r.concat(Ni(t)) : [r, Ni(t)] : Ni(t)
    ) : r,
    scopeId: e.scopeId,
    slotScopeIds: e.slotScopeIds,
    children: l,
    target: e.target,
    targetStart: e.targetStart,
    targetAnchor: e.targetAnchor,
    staticCount: e.staticCount,
    shapeFlag: e.shapeFlag,
    // if the vnode is cloned with extra props, we can no longer assume its
    // existing patch flag to be reliable and need to add the FULL_PROPS flag.
    // note: preserve flag for fragments since they use the flag for children
    // fast paths only.
    patchFlag: t && e.type !== ge ? s === -1 ? 16 : s | 16 : s,
    dynamicProps: e.dynamicProps,
    dynamicChildren: e.dynamicChildren,
    appContext: e.appContext,
    dirs: e.dirs,
    transition: a,
    // These should technically only be non-null on mounted VNodes. However,
    // they *should* be copied for kept-alive vnodes. So we just always copy
    // them since them being non-null during a mount doesn't affect the logic as
    // they will simply be overwritten.
    component: e.component,
    suspense: e.suspense,
    ssContent: e.ssContent && no(e.ssContent),
    ssFallback: e.ssFallback && no(e.ssFallback),
    placeholder: e.placeholder,
    el: e.el,
    anchor: e.anchor,
    ctx: e.ctx,
    ce: e.ce
  };
  return a && o && Rs(
    c,
    a.clone(c)
  ), c;
}
function Ae(e = " ", t = 0) {
  return Pe(dr, null, e, t);
}
function Pl(e, t) {
  const n = Pe(Ci, null, e);
  return n.staticCount = t, n;
}
function ce(e = "", t = !1) {
  return t ? ($(), Xe(an, null, e)) : Pe(an, null, e);
}
function Bt(e) {
  return e == null || typeof e == "boolean" ? Pe(an) : be(e) ? Pe(
    ge,
    null,
    // #3666, avoid reference pollution when reusing vnode
    e.slice()
  ) : Do(e) ? pn(e) : Pe(dr, null, String(e));
}
function pn(e) {
  return e.el === null && e.patchFlag !== -1 || e.memo ? e : no(e);
}
function Ls(e, t) {
  let n = 0;
  const { shapeFlag: o } = e;
  if (t == null)
    t = null;
  else if (be(t))
    n = 16;
  else if (typeof t == "object")
    if (o & 65) {
      const i = t.default;
      i && (i._c && (i._d = !1), Ls(e, i()), i._c && (i._d = !0));
      return;
    } else {
      n = 32;
      const i = t._;
      !i && !Lu(t) ? t._ctx = ot : i === 3 && ot && (ot.slots._ === 1 ? t._ = 1 : (t._ = 2, e.patchFlag |= 1024));
    }
  else Ee(t) ? (t = { default: t, _ctx: ot }, n = 32) : (t = String(t), o & 64 ? (n = 16, t = [Ae(t)]) : n = 8);
  e.children = t, e.shapeFlag |= n;
}
function Fs(...e) {
  const t = {};
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    for (const i in o)
      if (i === "class")
        t.class !== o.class && (t.class = Ze([t.class, o.class]));
      else if (i === "style")
        t.style = it([t.style, o.style]);
      else if (Qi(i)) {
        const r = t[i], s = o[i];
        s && r !== s && !(be(r) && r.includes(s)) && (t[i] = r ? [].concat(r, s) : s);
      } else i !== "" && (t[i] = o[i]);
  }
  return t;
}
function Dt(e, t, n, o = null) {
  Gt(e, t, 7, [
    n,
    o
  ]);
}
const Nh = Bu();
let kh = 0;
function Th(e, t, n) {
  const o = e.type, i = (t ? t.appContext : e.appContext) || Nh, r = {
    uid: kh++,
    vnode: e,
    type: o,
    parent: t,
    appContext: i,
    root: null,
    // to be immediately set
    next: null,
    subTree: null,
    // will be set synchronously right after creation
    effect: null,
    update: null,
    // will be set synchronously right after creation
    job: null,
    scope: new Qa(
      !0
      /* detached */
    ),
    render: null,
    proxy: null,
    exposed: null,
    exposeProxy: null,
    withProxy: null,
    provides: t ? t.provides : Object.create(i.provides),
    ids: t ? t.ids : ["", 0, 0],
    accessCache: null,
    renderCache: [],
    // local resolved assets
    components: null,
    directives: null,
    // resolved props and emits options
    propsOptions: Uu(o, i),
    emitsOptions: Zu(o, i),
    // emit
    emit: null,
    // to be set immediately
    emitted: null,
    // props default value
    propsDefaults: He,
    // inheritAttrs
    inheritAttrs: o.inheritAttrs,
    // state
    ctx: He,
    data: He,
    props: He,
    attrs: He,
    slots: He,
    refs: He,
    setupState: He,
    setupContext: null,
    // suspense related
    suspense: n,
    suspenseId: n ? n.pendingId : 0,
    asyncDep: null,
    asyncResolved: !1,
    // lifecycle hooks
    // not using enums here because it results in computed properties
    isMounted: !1,
    isUnmounted: !1,
    isDeactivated: !1,
    bc: null,
    c: null,
    bm: null,
    m: null,
    bu: null,
    u: null,
    um: null,
    bum: null,
    da: null,
    a: null,
    rtg: null,
    rtc: null,
    ec: null,
    sp: null
  };
  return r.ctx = { _: r }, r.root = t ? t.root : r, r.emit = mh.bind(null, r), e.ce && e.ce(r), r;
}
let ut = null;
const xn = () => ut || ot;
let Fi, ls;
{
  const e = or(), t = (n, o) => {
    let i;
    return (i = e[n]) || (i = e[n] = []), i.push(o), (r) => {
      i.length > 1 ? i.forEach((s) => s(r)) : i[0](r);
    };
  };
  Fi = t(
    "__VUE_INSTANCE_SETTERS__",
    (n) => ut = n
  ), ls = t(
    "__VUE_SSR_SETTERS__",
    (n) => Ro = n
  );
}
const Zo = (e) => {
  const t = ut;
  return Fi(e), e.scope.on(), () => {
    e.scope.off(), Fi(t);
  };
}, Al = () => {
  ut && ut.scope.off(), Fi(null);
};
function ec(e) {
  return e.vnode.shapeFlag & 4;
}
let Ro = !1;
function Mh(e, t = !1, n = !1) {
  t && ls(t);
  const { props: o, children: i } = e.vnode, r = ec(e);
  oh(e, o, r, t), lh(e, i, n || t);
  const s = r ? Ih(e, t) : void 0;
  return t && ls(!1), s;
}
function Ih(e, t) {
  const n = e.type;
  e.accessCache = /* @__PURE__ */ Object.create(null), e.proxy = new Proxy(e.ctx, Wf);
  const { setup: o } = n;
  if (o) {
    sn();
    const i = e.setupContext = o.length > 1 ? nc(e) : null, r = Zo(e), s = jo(
      o,
      e,
      0,
      [
        e.props,
        i
      ]
    ), l = Wa(s);
    if (ln(), r(), (l || e.sp) && !Zn(e) && Nu(e), l) {
      if (s.then(Al, Al), t)
        return s.then((a) => {
          Ol(e, a);
        }).catch((a) => {
          lr(a, e, 0);
        });
      e.asyncDep = s;
    } else
      Ol(e, s);
  } else
    tc(e);
}
function Ol(e, t, n) {
  Ee(t) ? e.type.__ssrInlineRender ? e.ssrRender = t : e.render = t : ze(t) && (e.setupState = vu(t)), tc(e);
}
function tc(e, t, n) {
  const o = e.type;
  e.render || (e.render = o.render || Lt);
  {
    const i = Zo(e);
    sn();
    try {
      Zf(e);
    } finally {
      ln(), i();
    }
  }
}
const $h = {
  get(e, t) {
    return at(e, "get", ""), e[t];
  }
};
function nc(e) {
  const t = (n) => {
    e.exposed = n || {};
  };
  return {
    attrs: new Proxy(e.attrs, $h),
    slots: e.slots,
    emit: e.emit,
    expose: t
  };
}
function fr(e) {
  return e.exposed ? e.exposeProxy || (e.exposeProxy = new Proxy(vu(Eo(e.exposed)), {
    get(t, n) {
      if (n in t)
        return t[n];
      if (n in ko)
        return ko[n](e);
    },
    has(t, n) {
      return n in t || n in ko;
    }
  })) : e.proxy;
}
function Ph(e, t = !0) {
  return Ee(e) ? e.displayName || e.name : e.name || t && e.__name;
}
function Ah(e) {
  return Ee(e) && "__vccOpts" in e;
}
const _e = (e, t) => kf(e, t, Ro);
function Re(e, t, n) {
  try {
    Li(-1);
    const o = arguments.length;
    return o === 2 ? ze(t) && !be(t) ? Do(t) ? Pe(e, null, [t]) : Pe(e, t) : Pe(e, null, t) : (o > 3 ? n = Array.prototype.slice.call(arguments, 2) : o === 3 && Do(n) && (n = [n]), Pe(e, t, n));
  } finally {
    Li(1);
  }
}
function Oh(e, t) {
  const n = e.memo;
  if (n.length != t.length)
    return !1;
  for (let o = 0; o < n.length; o++)
    if (on(n[o], t[o]))
      return !1;
  return to > 0 && yt && yt.push(e), !0;
}
const Dh = "3.5.24";
let as;
const Dl = typeof window < "u" && window.trustedTypes;
if (Dl)
  try {
    as = /* @__PURE__ */ Dl.createPolicy("vue", {
      createHTML: (e) => e
    });
  } catch {
  }
const oc = as ? (e) => as.createHTML(e) : (e) => e, Rh = "http://www.w3.org/2000/svg", Vh = "http://www.w3.org/1998/Math/MathML", qt = typeof document < "u" ? document : null, Rl = qt && /* @__PURE__ */ qt.createElement("template"), Bh = {
  insert: (e, t, n) => {
    t.insertBefore(e, n || null);
  },
  remove: (e) => {
    const t = e.parentNode;
    t && t.removeChild(e);
  },
  createElement: (e, t, n, o) => {
    const i = t === "svg" ? qt.createElementNS(Rh, e) : t === "mathml" ? qt.createElementNS(Vh, e) : n ? qt.createElement(e, { is: n }) : qt.createElement(e);
    return e === "select" && o && o.multiple != null && i.setAttribute("multiple", o.multiple), i;
  },
  createText: (e) => qt.createTextNode(e),
  createComment: (e) => qt.createComment(e),
  setText: (e, t) => {
    e.nodeValue = t;
  },
  setElementText: (e, t) => {
    e.textContent = t;
  },
  parentNode: (e) => e.parentNode,
  nextSibling: (e) => e.nextSibling,
  querySelector: (e) => qt.querySelector(e),
  setScopeId(e, t) {
    e.setAttribute(t, "");
  },
  // __UNSAFE__
  // Reason: innerHTML.
  // Static content here can only come from compiled templates.
  // As long as the user only uses trusted templates, this is safe.
  insertStaticContent(e, t, n, o, i, r) {
    const s = n ? n.previousSibling : t.lastChild;
    if (i && (i === r || i.nextSibling))
      for (; t.insertBefore(i.cloneNode(!0), n), !(i === r || !(i = i.nextSibling)); )
        ;
    else {
      Rl.innerHTML = oc(
        o === "svg" ? `<svg>${e}</svg>` : o === "mathml" ? `<math>${e}</math>` : e
      );
      const l = Rl.content;
      if (o === "svg" || o === "mathml") {
        const a = l.firstChild;
        for (; a.firstChild; )
          l.appendChild(a.firstChild);
        l.removeChild(a);
      }
      t.insertBefore(l, n);
    }
    return [
      // first
      s ? s.nextSibling : t.firstChild,
      // last
      n ? n.previousSibling : t.lastChild
    ];
  }
}, zh = /* @__PURE__ */ Symbol("_vtc");
function Hh(e, t, n) {
  const o = e[zh];
  o && (t = (t ? [t, ...o] : [...o]).join(" ")), t == null ? e.removeAttribute("class") : n ? e.setAttribute("class", t) : e.className = t;
}
const Vl = /* @__PURE__ */ Symbol("_vod"), Lh = /* @__PURE__ */ Symbol("_vsh"), Fh = /* @__PURE__ */ Symbol(""), Uh = /(?:^|;)\s*display\s*:/;
function Gh(e, t, n) {
  const o = e.style, i = Ke(n);
  let r = !1;
  if (n && !i) {
    if (t)
      if (Ke(t))
        for (const s of t.split(";")) {
          const l = s.slice(0, s.indexOf(":")).trim();
          n[l] == null && ki(o, l, "");
        }
      else
        for (const s in t)
          n[s] == null && ki(o, s, "");
    for (const s in n)
      s === "display" && (r = !0), ki(o, s, n[s]);
  } else if (i) {
    if (t !== n) {
      const s = o[Fh];
      s && (n += ";" + s), o.cssText = n, r = Uh.test(n);
    }
  } else t && e.removeAttribute("style");
  Vl in e && (e[Vl] = r ? o.display : "", e[Lh] && (o.display = "none"));
}
const Bl = /\s*!important$/;
function ki(e, t, n) {
  if (be(n))
    n.forEach((o) => ki(e, t, o));
  else if (n == null && (n = ""), t.startsWith("--"))
    e.setProperty(t, n);
  else {
    const o = Yh(e, t);
    Bl.test(n) ? e.setProperty(
      bn(o),
      n.replace(Bl, ""),
      "important"
    ) : e[o] = n;
  }
}
const zl = ["Webkit", "Moz", "ms"], Vr = {};
function Yh(e, t) {
  const n = Vr[t];
  if (n)
    return n;
  let o = Tt(t);
  if (o !== "filter" && o in e)
    return Vr[t] = o;
  o = tr(o);
  for (let i = 0; i < zl.length; i++) {
    const r = zl[i] + o;
    if (r in e)
      return Vr[t] = r;
  }
  return t;
}
const Hl = "http://www.w3.org/1999/xlink";
function Ll(e, t, n, o, i, r = Zd(t)) {
  o && t.startsWith("xlink:") ? n == null ? e.removeAttributeNS(Hl, t.slice(6, t.length)) : e.setAttributeNS(Hl, t, n) : n == null || r && !Za(n) ? e.removeAttribute(t) : e.setAttribute(
    t,
    r ? "" : At(n) ? String(n) : n
  );
}
function Fl(e, t, n, o, i) {
  if (t === "innerHTML" || t === "textContent") {
    n != null && (e[t] = t === "innerHTML" ? oc(n) : n);
    return;
  }
  const r = e.tagName;
  if (t === "value" && r !== "PROGRESS" && // custom elements may use _value internally
  !r.includes("-")) {
    const l = r === "OPTION" ? e.getAttribute("value") || "" : e.value, a = n == null ? (
      // #11647: value should be set as empty string for null and undefined,
      // but <input type="checkbox"> should be set as 'on'.
      e.type === "checkbox" ? "on" : ""
    ) : String(n);
    (l !== a || !("_value" in e)) && (e.value = a), n == null && e.removeAttribute(t), e._value = n;
    return;
  }
  let s = !1;
  if (n === "" || n == null) {
    const l = typeof e[t];
    l === "boolean" ? n = Za(n) : n == null && l === "string" ? (n = "", s = !0) : l === "number" && (n = 0, s = !0);
  }
  try {
    e[t] = n;
  } catch {
  }
  s && e.removeAttribute(i || t);
}
function vn(e, t, n, o) {
  e.addEventListener(t, n, o);
}
function Wh(e, t, n, o) {
  e.removeEventListener(t, n, o);
}
const Ul = /* @__PURE__ */ Symbol("_vei");
function Kh(e, t, n, o, i = null) {
  const r = e[Ul] || (e[Ul] = {}), s = r[t];
  if (o && s)
    s.value = o;
  else {
    const [l, a] = Xh(t);
    if (o) {
      const u = r[t] = qh(
        o,
        i
      );
      vn(e, l, u, a);
    } else s && (Wh(e, l, s, a), r[t] = void 0);
  }
}
const Gl = /(?:Once|Passive|Capture)$/;
function Xh(e) {
  let t;
  if (Gl.test(e)) {
    t = {};
    let o;
    for (; o = e.match(Gl); )
      e = e.slice(0, e.length - o[0].length), t[o[0].toLowerCase()] = !0;
  }
  return [e[2] === ":" ? e.slice(3) : bn(e.slice(2)), t];
}
let Br = 0;
const jh = /* @__PURE__ */ Promise.resolve(), Zh = () => Br || (jh.then(() => Br = 0), Br = Date.now());
function qh(e, t) {
  const n = (o) => {
    if (!o._vts)
      o._vts = Date.now();
    else if (o._vts <= n.attached)
      return;
    Gt(
      Jh(o, n.value),
      t,
      5,
      [o]
    );
  };
  return n.value = e, n.attached = Zh(), n;
}
function Jh(e, t) {
  if (be(t)) {
    const n = e.stopImmediatePropagation;
    return e.stopImmediatePropagation = () => {
      n.call(e), e._stopped = !0;
    }, t.map(
      (o) => (i) => !i._stopped && o && o(i)
    );
  } else
    return t;
}
const Yl = (e) => e.charCodeAt(0) === 111 && e.charCodeAt(1) === 110 && // lowercase letter
e.charCodeAt(2) > 96 && e.charCodeAt(2) < 123, Qh = (e, t, n, o, i, r) => {
  const s = i === "svg";
  t === "class" ? Hh(e, o, s) : t === "style" ? Gh(e, n, o) : Qi(t) ? Es(t) || Kh(e, t, n, o, r) : (t[0] === "." ? (t = t.slice(1), !0) : t[0] === "^" ? (t = t.slice(1), !1) : ep(e, t, o, s)) ? (Fl(e, t, o), !e.tagName.includes("-") && (t === "value" || t === "checked" || t === "selected") && Ll(e, t, o, s, r, t !== "value")) : /* #11081 force set props for possible async custom element */ e._isVueCE && (/[A-Z]/.test(t) || !Ke(o)) ? Fl(e, Tt(t), o, r, t) : (t === "true-value" ? e._trueValue = o : t === "false-value" && (e._falseValue = o), Ll(e, t, o, s));
};
function ep(e, t, n, o) {
  if (o)
    return !!(t === "innerHTML" || t === "textContent" || t in e && Yl(t) && Ee(n));
  if (t === "spellcheck" || t === "draggable" || t === "translate" || t === "autocorrect" || t === "sandbox" && e.tagName === "IFRAME" || t === "form" || t === "list" && e.tagName === "INPUT" || t === "type" && e.tagName === "TEXTAREA")
    return !1;
  if (t === "width" || t === "height") {
    const i = e.tagName;
    if (i === "IMG" || i === "VIDEO" || i === "CANVAS" || i === "SOURCE")
      return !1;
  }
  return Yl(t) && Ke(n) ? !1 : t in e;
}
const oo = (e) => {
  const t = e.props["onUpdate:modelValue"] || !1;
  return be(t) ? (n) => xi(t, n) : t;
};
function tp(e) {
  e.target.composing = !0;
}
function Wl(e) {
  const t = e.target;
  t.composing && (t.composing = !1, t.dispatchEvent(new Event("input")));
}
const rn = /* @__PURE__ */ Symbol("_assign");
function Kl(e, t, n) {
  return t && (e = e.trim()), n && (e = nr(e)), e;
}
const Mt = {
  created(e, { modifiers: { lazy: t, trim: n, number: o } }, i) {
    e[rn] = oo(i);
    const r = o || i.props && i.props.type === "number";
    vn(e, t ? "change" : "input", (s) => {
      s.target.composing || e[rn](Kl(e.value, n, r));
    }), (n || r) && vn(e, "change", () => {
      e.value = Kl(e.value, n, r);
    }), t || (vn(e, "compositionstart", tp), vn(e, "compositionend", Wl), vn(e, "change", Wl));
  },
  // set value on mounted so it's after min/max for type="range"
  mounted(e, { value: t }) {
    e.value = t ?? "";
  },
  beforeUpdate(e, { value: t, oldValue: n, modifiers: { lazy: o, trim: i, number: r } }, s) {
    if (e[rn] = oo(s), e.composing) return;
    const l = (r || e.type === "number") && !/^0\d/.test(e.value) ? nr(e.value) : e.value, a = t ?? "";
    l !== a && (document.activeElement === e && e.type !== "range" && (o && t === n || i && e.value.trim() === a) || (e.value = a));
  }
}, zr = {
  // #4096 array checkboxes need to be deep traversed
  deep: !0,
  created(e, t, n) {
    e[rn] = oo(n), vn(e, "change", () => {
      const o = e._modelValue, i = Vo(e), r = e.checked, s = e[rn];
      if (be(o)) {
        const l = ks(o, i), a = l !== -1;
        if (r && !a)
          s(o.concat(i));
        else if (!r && a) {
          const u = [...o];
          u.splice(l, 1), s(u);
        }
      } else if (uo(o)) {
        const l = new Set(o);
        r ? l.add(i) : l.delete(i), s(l);
      } else
        s(ic(e, r));
    });
  },
  // set initial checked on mount to wait for true-value/false-value
  mounted: Xl,
  beforeUpdate(e, t, n) {
    e[rn] = oo(n), Xl(e, t, n);
  }
};
function Xl(e, { value: t, oldValue: n }, o) {
  e._modelValue = t;
  let i;
  if (be(t))
    i = ks(t, o.props.value) > -1;
  else if (uo(t))
    i = t.has(o.props.value);
  else {
    if (t === n) return;
    i = Xo(t, ic(e, !0));
  }
  e.checked !== i && (e.checked = i);
}
const Nn = {
  // <select multiple> value need to be deep traversed
  deep: !0,
  created(e, { value: t, modifiers: { number: n } }, o) {
    const i = uo(t);
    vn(e, "change", () => {
      const r = Array.prototype.filter.call(e.options, (s) => s.selected).map(
        (s) => n ? nr(Vo(s)) : Vo(s)
      );
      e[rn](
        e.multiple ? i ? new Set(r) : r : r[0]
      ), e._assigning = !0, mt(() => {
        e._assigning = !1;
      });
    }), e[rn] = oo(o);
  },
  // set value in mounted & updated because <select> relies on its children
  // <option>s.
  mounted(e, { value: t }) {
    jl(e, t);
  },
  beforeUpdate(e, t, n) {
    e[rn] = oo(n);
  },
  updated(e, { value: t }) {
    e._assigning || jl(e, t);
  }
};
function jl(e, t) {
  const n = e.multiple, o = be(t);
  if (!(n && !o && !uo(t))) {
    for (let i = 0, r = e.options.length; i < r; i++) {
      const s = e.options[i], l = Vo(s);
      if (n)
        if (o) {
          const a = typeof l;
          a === "string" || a === "number" ? s.selected = t.some((u) => String(u) === String(l)) : s.selected = ks(t, l) > -1;
        } else
          s.selected = t.has(l);
      else if (Xo(Vo(s), t)) {
        e.selectedIndex !== i && (e.selectedIndex = i);
        return;
      }
    }
    !n && e.selectedIndex !== -1 && (e.selectedIndex = -1);
  }
}
function Vo(e) {
  return "_value" in e ? e._value : e.value;
}
function ic(e, t) {
  const n = t ? "_trueValue" : "_falseValue";
  return n in e ? e[n] : t;
}
const np = ["ctrl", "shift", "alt", "meta"], op = {
  stop: (e) => e.stopPropagation(),
  prevent: (e) => e.preventDefault(),
  self: (e) => e.target !== e.currentTarget,
  ctrl: (e) => !e.ctrlKey,
  shift: (e) => !e.shiftKey,
  alt: (e) => !e.altKey,
  meta: (e) => !e.metaKey,
  left: (e) => "button" in e && e.button !== 0,
  middle: (e) => "button" in e && e.button !== 1,
  right: (e) => "button" in e && e.button !== 2,
  exact: (e, t) => np.some((n) => e[`${n}Key`] && !t.includes(n))
}, Hr = (e, t) => {
  const n = e._withMods || (e._withMods = {}), o = t.join(".");
  return n[o] || (n[o] = ((i, ...r) => {
    for (let s = 0; s < t.length; s++) {
      const l = op[t[s]];
      if (l && l(i, t)) return;
    }
    return e(i, ...r);
  }));
}, ip = {
  esc: "escape",
  space: " ",
  up: "arrow-up",
  left: "arrow-left",
  right: "arrow-right",
  down: "arrow-down",
  delete: "backspace"
}, Zl = (e, t) => {
  const n = e._withKeys || (e._withKeys = {}), o = t.join(".");
  return n[o] || (n[o] = ((i) => {
    if (!("key" in i))
      return;
    const r = bn(i.key);
    if (t.some(
      (s) => s === r || ip[s] === r
    ))
      return e(i);
  }));
}, rp = /* @__PURE__ */ ct({ patchProp: Qh }, Bh);
let ql;
function sp() {
  return ql || (ql = uh(rp));
}
const lp = ((...e) => {
  const t = sp().createApp(...e), { mount: n } = t;
  return t.mount = (o) => {
    const i = up(o);
    if (!i) return;
    const r = t._component;
    !Ee(r) && !r.render && !r.template && (r.template = i.innerHTML), i.nodeType === 1 && (i.textContent = "");
    const s = n(i, !1, ap(i));
    return i instanceof Element && (i.removeAttribute("v-cloak"), i.setAttribute("data-v-app", "")), s;
  }, t;
});
function ap(e) {
  if (e instanceof SVGElement)
    return "svg";
  if (typeof MathMLElement == "function" && e instanceof MathMLElement)
    return "mathml";
}
function up(e) {
  return Ke(e) ? document.querySelector(e) : e;
}
function Bo(e) {
  return Ts() ? (Si(e), !0) : !1;
}
function en(e) {
  return typeof e == "function" ? e() : ue(e);
}
const cp = typeof window < "u" && typeof document < "u", dp = (e) => typeof e < "u", fp = Object.prototype.toString, hp = (e) => fp.call(e) === "[object Object]", pp = () => {
};
function gp(e, t) {
  function n(...o) {
    return new Promise((i, r) => {
      Promise.resolve(e(() => t.apply(this, o), { fn: t, thisArg: this, args: o })).then(i).catch(r);
    });
  }
  return n;
}
const rc = (e) => e();
function vp(e = rc) {
  const t = me(!0);
  function n() {
    t.value = !1;
  }
  function o() {
    t.value = !0;
  }
  const i = (...r) => {
    t.value && e(...r);
  };
  return { isActive: Oi(t), pause: n, resume: o, eventFilter: i };
}
function Jl(e, t = !1, n = "Timeout") {
  return new Promise((o, i) => {
    setTimeout(t ? () => i(n) : o, e);
  });
}
function mp(e, t, n = {}) {
  const {
    eventFilter: o = rc,
    ...i
  } = n;
  return Ie(
    e,
    gp(
      o,
      t
    ),
    i
  );
}
function Fn(e, t, n = {}) {
  const {
    eventFilter: o,
    ...i
  } = n, { eventFilter: r, pause: s, resume: l, isActive: a } = vp(o);
  return { stop: mp(
    e,
    t,
    {
      ...i,
      eventFilter: r
    }
  ), pause: s, resume: l, isActive: a };
}
function yp(e, t = {}) {
  if (!qe(e))
    return Sf(e);
  const n = Array.isArray(e.value) ? Array.from({ length: e.value.length }) : {};
  for (const o in e.value)
    n[o] = xf(() => ({
      get() {
        return e.value[o];
      },
      set(i) {
        var r;
        if ((r = en(t.replaceRef)) != null ? r : !0)
          if (Array.isArray(e.value)) {
            const l = [...e.value];
            l[o] = i, e.value = l;
          } else {
            const l = { ...e.value, [o]: i };
            Object.setPrototypeOf(l, Object.getPrototypeOf(e.value)), e.value = l;
          }
        else
          e.value[o] = i;
      }
    }));
  return n;
}
function us(e, t = !1) {
  function n(d, { flush: v = "sync", deep: m = !1, timeout: T, throwOnTimeout: N } = {}) {
    let I = null;
    const z = [new Promise((E) => {
      I = Ie(
        e,
        (k) => {
          d(k) !== t && (I?.(), E(k));
        },
        {
          flush: v,
          deep: m,
          immediate: !0
        }
      );
    })];
    return T != null && z.push(
      Jl(T, N).then(() => en(e)).finally(() => I?.())
    ), Promise.race(z);
  }
  function o(d, v) {
    if (!qe(d))
      return n((k) => k === d, v);
    const { flush: m = "sync", deep: T = !1, timeout: N, throwOnTimeout: I } = v ?? {};
    let P = null;
    const E = [new Promise((k) => {
      P = Ie(
        [e, d],
        ([Y, q]) => {
          t !== (Y === q) && (P?.(), k(Y));
        },
        {
          flush: m,
          deep: T,
          immediate: !0
        }
      );
    })];
    return N != null && E.push(
      Jl(N, I).then(() => en(e)).finally(() => (P?.(), en(e)))
    ), Promise.race(E);
  }
  function i(d) {
    return n((v) => !!v, d);
  }
  function r(d) {
    return o(null, d);
  }
  function s(d) {
    return o(void 0, d);
  }
  function l(d) {
    return n(Number.isNaN, d);
  }
  function a(d, v) {
    return n((m) => {
      const T = Array.from(m);
      return T.includes(d) || T.includes(en(d));
    }, v);
  }
  function u(d) {
    return c(1, d);
  }
  function c(d = 1, v) {
    let m = -1;
    return n(() => (m += 1, m >= d), v);
  }
  return Array.isArray(en(e)) ? {
    toMatch: n,
    toContains: a,
    changed: u,
    changedTimes: c,
    get not() {
      return us(e, !t);
    }
  } : {
    toMatch: n,
    toBe: o,
    toBeTruthy: i,
    toBeNull: r,
    toBeNaN: l,
    toBeUndefined: s,
    changed: u,
    changedTimes: c,
    get not() {
      return us(e, !t);
    }
  };
}
function cs(e) {
  return us(e);
}
function _p(e) {
  var t;
  const n = en(e);
  return (t = n?.$el) != null ? t : n;
}
const sc = cp ? window : void 0;
function lc(...e) {
  let t, n, o, i;
  if (typeof e[0] == "string" || Array.isArray(e[0]) ? ([n, o, i] = e, t = sc) : [t, n, o, i] = e, !t)
    return pp;
  Array.isArray(n) || (n = [n]), Array.isArray(o) || (o = [o]);
  const r = [], s = () => {
    r.forEach((c) => c()), r.length = 0;
  }, l = (c, d, v, m) => (c.addEventListener(d, v, m), () => c.removeEventListener(d, v, m)), a = Ie(
    () => [_p(t), en(i)],
    ([c, d]) => {
      if (s(), !c)
        return;
      const v = hp(d) ? { ...d } : d;
      r.push(
        ...n.flatMap((m) => o.map((T) => l(c, m, T, v)))
      );
    },
    { immediate: !0, flush: "post" }
  ), u = () => {
    a(), s();
  };
  return Bo(u), u;
}
function wp(e) {
  return typeof e == "function" ? e : typeof e == "string" ? (t) => t.key === e : Array.isArray(e) ? (t) => e.includes(t.key) : () => !0;
}
function Ql(...e) {
  let t, n, o = {};
  e.length === 3 ? (t = e[0], n = e[1], o = e[2]) : e.length === 2 ? typeof e[1] == "object" ? (t = !0, n = e[0], o = e[1]) : (t = e[0], n = e[1]) : (t = !0, n = e[0]);
  const {
    target: i = sc,
    eventName: r = "keydown",
    passive: s = !1,
    dedupe: l = !1
  } = o, a = wp(t);
  return lc(i, r, (c) => {
    c.repeat && en(l) || a(c) && n(c);
  }, s);
}
function bp(e) {
  return JSON.parse(JSON.stringify(e));
}
function Lr(e, t, n, o = {}) {
  var i, r, s;
  const {
    clone: l = !1,
    passive: a = !1,
    eventName: u,
    deep: c = !1,
    defaultValue: d,
    shouldEmit: v
  } = o, m = xn(), T = n || m?.emit || ((i = m?.$emit) == null ? void 0 : i.bind(m)) || ((s = (r = m?.proxy) == null ? void 0 : r.$emit) == null ? void 0 : s.bind(m?.proxy));
  let N = u;
  t || (t = "modelValue"), N = N || `update:${t.toString()}`;
  const I = (E) => l ? typeof l == "function" ? l(E) : bp(E) : E, P = () => dp(e[t]) ? I(e[t]) : d, z = (E) => {
    v ? v(E) && T(N, E) : T(N, E);
  };
  if (a) {
    const E = P(), k = me(E);
    let Y = !1;
    return Ie(
      () => e[t],
      (q) => {
        Y || (Y = !0, k.value = I(q), mt(() => Y = !1));
      }
    ), Ie(
      k,
      (q) => {
        !Y && (q !== e[t] || c) && z(q);
      },
      { deep: c }
    ), k;
  } else
    return _e({
      get() {
        return P();
      },
      set(E) {
        z(E);
      }
    });
}
var xp = { value: () => {
} };
function hr() {
  for (var e = 0, t = arguments.length, n = {}, o; e < t; ++e) {
    if (!(o = arguments[e] + "") || o in n || /[\s.]/.test(o))
      throw new Error("illegal type: " + o);
    n[o] = [];
  }
  return new Ti(n);
}
function Ti(e) {
  this._ = e;
}
function Sp(e, t) {
  return e.trim().split(/^|\s+/).map(function(n) {
    var o = "", i = n.indexOf(".");
    if (i >= 0 && (o = n.slice(i + 1), n = n.slice(0, i)), n && !t.hasOwnProperty(n))
      throw new Error("unknown type: " + n);
    return { type: n, name: o };
  });
}
Ti.prototype = hr.prototype = {
  constructor: Ti,
  on: function(e, t) {
    var n = this._, o = Sp(e + "", n), i, r = -1, s = o.length;
    if (arguments.length < 2) {
      for (; ++r < s; )
        if ((i = (e = o[r]).type) && (i = Ep(n[i], e.name)))
          return i;
      return;
    }
    if (t != null && typeof t != "function")
      throw new Error("invalid callback: " + t);
    for (; ++r < s; )
      if (i = (e = o[r]).type)
        n[i] = ea(n[i], e.name, t);
      else if (t == null)
        for (i in n)
          n[i] = ea(n[i], e.name, null);
    return this;
  },
  copy: function() {
    var e = {}, t = this._;
    for (var n in t)
      e[n] = t[n].slice();
    return new Ti(e);
  },
  call: function(e, t) {
    if ((i = arguments.length - 2) > 0)
      for (var n = new Array(i), o = 0, i, r; o < i; ++o)
        n[o] = arguments[o + 2];
    if (!this._.hasOwnProperty(e))
      throw new Error("unknown type: " + e);
    for (r = this._[e], o = 0, i = r.length; o < i; ++o)
      r[o].value.apply(t, n);
  },
  apply: function(e, t, n) {
    if (!this._.hasOwnProperty(e))
      throw new Error("unknown type: " + e);
    for (var o = this._[e], i = 0, r = o.length; i < r; ++i)
      o[i].value.apply(t, n);
  }
};
function Ep(e, t) {
  for (var n = 0, o = e.length, i; n < o; ++n)
    if ((i = e[n]).name === t)
      return i.value;
}
function ea(e, t, n) {
  for (var o = 0, i = e.length; o < i; ++o)
    if (e[o].name === t) {
      e[o] = xp, e = e.slice(0, o).concat(e.slice(o + 1));
      break;
    }
  return n != null && e.push({ name: t, value: n }), e;
}
var ds = "http://www.w3.org/1999/xhtml";
const ta = {
  svg: "http://www.w3.org/2000/svg",
  xhtml: ds,
  xlink: "http://www.w3.org/1999/xlink",
  xml: "http://www.w3.org/XML/1998/namespace",
  xmlns: "http://www.w3.org/2000/xmlns/"
};
function pr(e) {
  var t = e += "", n = t.indexOf(":");
  return n >= 0 && (t = e.slice(0, n)) !== "xmlns" && (e = e.slice(n + 1)), ta.hasOwnProperty(t) ? { space: ta[t], local: e } : e;
}
function Cp(e) {
  return function() {
    var t = this.ownerDocument, n = this.namespaceURI;
    return n === ds && t.documentElement.namespaceURI === ds ? t.createElement(e) : t.createElementNS(n, e);
  };
}
function Np(e) {
  return function() {
    return this.ownerDocument.createElementNS(e.space, e.local);
  };
}
function ac(e) {
  var t = pr(e);
  return (t.local ? Np : Cp)(t);
}
function kp() {
}
function Us(e) {
  return e == null ? kp : function() {
    return this.querySelector(e);
  };
}
function Tp(e) {
  typeof e != "function" && (e = Us(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = new Array(s), a, u, c = 0; c < s; ++c)
      (a = r[c]) && (u = e.call(a, a.__data__, c, r)) && ("__data__" in a && (u.__data__ = a.__data__), l[c] = u);
  return new bt(o, this._parents);
}
function Mp(e) {
  return e == null ? [] : Array.isArray(e) ? e : Array.from(e);
}
function Ip() {
  return [];
}
function uc(e) {
  return e == null ? Ip : function() {
    return this.querySelectorAll(e);
  };
}
function $p(e) {
  return function() {
    return Mp(e.apply(this, arguments));
  };
}
function Pp(e) {
  typeof e == "function" ? e = $p(e) : e = uc(e);
  for (var t = this._groups, n = t.length, o = [], i = [], r = 0; r < n; ++r)
    for (var s = t[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && (o.push(e.call(a, a.__data__, u, s)), i.push(a));
  return new bt(o, i);
}
function cc(e) {
  return function() {
    return this.matches(e);
  };
}
function dc(e) {
  return function(t) {
    return t.matches(e);
  };
}
var Ap = Array.prototype.find;
function Op(e) {
  return function() {
    return Ap.call(this.children, e);
  };
}
function Dp() {
  return this.firstElementChild;
}
function Rp(e) {
  return this.select(e == null ? Dp : Op(typeof e == "function" ? e : dc(e)));
}
var Vp = Array.prototype.filter;
function Bp() {
  return Array.from(this.children);
}
function zp(e) {
  return function() {
    return Vp.call(this.children, e);
  };
}
function Hp(e) {
  return this.selectAll(e == null ? Bp : zp(typeof e == "function" ? e : dc(e)));
}
function Lp(e) {
  typeof e != "function" && (e = cc(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new bt(o, this._parents);
}
function fc(e) {
  return new Array(e.length);
}
function Fp() {
  return new bt(this._enter || this._groups.map(fc), this._parents);
}
function Ui(e, t) {
  this.ownerDocument = e.ownerDocument, this.namespaceURI = e.namespaceURI, this._next = null, this._parent = e, this.__data__ = t;
}
Ui.prototype = {
  constructor: Ui,
  appendChild: function(e) {
    return this._parent.insertBefore(e, this._next);
  },
  insertBefore: function(e, t) {
    return this._parent.insertBefore(e, t);
  },
  querySelector: function(e) {
    return this._parent.querySelector(e);
  },
  querySelectorAll: function(e) {
    return this._parent.querySelectorAll(e);
  }
};
function Up(e) {
  return function() {
    return e;
  };
}
function Gp(e, t, n, o, i, r) {
  for (var s = 0, l, a = t.length, u = r.length; s < u; ++s)
    (l = t[s]) ? (l.__data__ = r[s], o[s] = l) : n[s] = new Ui(e, r[s]);
  for (; s < a; ++s)
    (l = t[s]) && (i[s] = l);
}
function Yp(e, t, n, o, i, r, s) {
  var l, a, u = /* @__PURE__ */ new Map(), c = t.length, d = r.length, v = new Array(c), m;
  for (l = 0; l < c; ++l)
    (a = t[l]) && (v[l] = m = s.call(a, a.__data__, l, t) + "", u.has(m) ? i[l] = a : u.set(m, a));
  for (l = 0; l < d; ++l)
    m = s.call(e, r[l], l, r) + "", (a = u.get(m)) ? (o[l] = a, a.__data__ = r[l], u.delete(m)) : n[l] = new Ui(e, r[l]);
  for (l = 0; l < c; ++l)
    (a = t[l]) && u.get(v[l]) === a && (i[l] = a);
}
function Wp(e) {
  return e.__data__;
}
function Kp(e, t) {
  if (!arguments.length)
    return Array.from(this, Wp);
  var n = t ? Yp : Gp, o = this._parents, i = this._groups;
  typeof e != "function" && (e = Up(e));
  for (var r = i.length, s = new Array(r), l = new Array(r), a = new Array(r), u = 0; u < r; ++u) {
    var c = o[u], d = i[u], v = d.length, m = Xp(e.call(c, c && c.__data__, u, o)), T = m.length, N = l[u] = new Array(T), I = s[u] = new Array(T), P = a[u] = new Array(v);
    n(c, d, N, I, P, m, t);
    for (var z = 0, E = 0, k, Y; z < T; ++z)
      if (k = N[z]) {
        for (z >= E && (E = z + 1); !(Y = I[E]) && ++E < T; )
          ;
        k._next = Y || null;
      }
  }
  return s = new bt(s, o), s._enter = l, s._exit = a, s;
}
function Xp(e) {
  return typeof e == "object" && "length" in e ? e : Array.from(e);
}
function jp() {
  return new bt(this._exit || this._groups.map(fc), this._parents);
}
function Zp(e, t, n) {
  var o = this.enter(), i = this, r = this.exit();
  return typeof e == "function" ? (o = e(o), o && (o = o.selection())) : o = o.append(e + ""), t != null && (i = t(i), i && (i = i.selection())), n == null ? r.remove() : n(r), o && i ? o.merge(i).order() : i;
}
function qp(e) {
  for (var t = e.selection ? e.selection() : e, n = this._groups, o = t._groups, i = n.length, r = o.length, s = Math.min(i, r), l = new Array(i), a = 0; a < s; ++a)
    for (var u = n[a], c = o[a], d = u.length, v = l[a] = new Array(d), m, T = 0; T < d; ++T)
      (m = u[T] || c[T]) && (v[T] = m);
  for (; a < i; ++a)
    l[a] = n[a];
  return new bt(l, this._parents);
}
function Jp() {
  for (var e = this._groups, t = -1, n = e.length; ++t < n; )
    for (var o = e[t], i = o.length - 1, r = o[i], s; --i >= 0; )
      (s = o[i]) && (r && s.compareDocumentPosition(r) ^ 4 && r.parentNode.insertBefore(s, r), r = s);
  return this;
}
function Qp(e) {
  e || (e = eg);
  function t(d, v) {
    return d && v ? e(d.__data__, v.__data__) : !d - !v;
  }
  for (var n = this._groups, o = n.length, i = new Array(o), r = 0; r < o; ++r) {
    for (var s = n[r], l = s.length, a = i[r] = new Array(l), u, c = 0; c < l; ++c)
      (u = s[c]) && (a[c] = u);
    a.sort(t);
  }
  return new bt(i, this._parents).order();
}
function eg(e, t) {
  return e < t ? -1 : e > t ? 1 : e >= t ? 0 : NaN;
}
function tg() {
  var e = arguments[0];
  return arguments[0] = this, e.apply(null, arguments), this;
}
function ng() {
  return Array.from(this);
}
function og() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length; i < r; ++i) {
      var s = o[i];
      if (s)
        return s;
    }
  return null;
}
function ig() {
  let e = 0;
  for (const t of this)
    ++e;
  return e;
}
function rg() {
  return !this.node();
}
function sg(e) {
  for (var t = this._groups, n = 0, o = t.length; n < o; ++n)
    for (var i = t[n], r = 0, s = i.length, l; r < s; ++r)
      (l = i[r]) && e.call(l, l.__data__, r, i);
  return this;
}
function lg(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function ag(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function ug(e, t) {
  return function() {
    this.setAttribute(e, t);
  };
}
function cg(e, t) {
  return function() {
    this.setAttributeNS(e.space, e.local, t);
  };
}
function dg(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttribute(e) : this.setAttribute(e, n);
  };
}
function fg(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? this.removeAttributeNS(e.space, e.local) : this.setAttributeNS(e.space, e.local, n);
  };
}
function hg(e, t) {
  var n = pr(e);
  if (arguments.length < 2) {
    var o = this.node();
    return n.local ? o.getAttributeNS(n.space, n.local) : o.getAttribute(n);
  }
  return this.each((t == null ? n.local ? ag : lg : typeof t == "function" ? n.local ? fg : dg : n.local ? cg : ug)(n, t));
}
function hc(e) {
  return e.ownerDocument && e.ownerDocument.defaultView || e.document && e || e.defaultView;
}
function pg(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function gg(e, t, n) {
  return function() {
    this.style.setProperty(e, t, n);
  };
}
function vg(e, t, n) {
  return function() {
    var o = t.apply(this, arguments);
    o == null ? this.style.removeProperty(e) : this.style.setProperty(e, o, n);
  };
}
function mg(e, t, n) {
  return arguments.length > 1 ? this.each((t == null ? pg : typeof t == "function" ? vg : gg)(e, t, n ?? "")) : io(this.node(), e);
}
function io(e, t) {
  return e.style.getPropertyValue(t) || hc(e).getComputedStyle(e, null).getPropertyValue(t);
}
function yg(e) {
  return function() {
    delete this[e];
  };
}
function _g(e, t) {
  return function() {
    this[e] = t;
  };
}
function wg(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    n == null ? delete this[e] : this[e] = n;
  };
}
function bg(e, t) {
  return arguments.length > 1 ? this.each((t == null ? yg : typeof t == "function" ? wg : _g)(e, t)) : this.node()[e];
}
function pc(e) {
  return e.trim().split(/^|\s+/);
}
function Gs(e) {
  return e.classList || new gc(e);
}
function gc(e) {
  this._node = e, this._names = pc(e.getAttribute("class") || "");
}
gc.prototype = {
  add: function(e) {
    var t = this._names.indexOf(e);
    t < 0 && (this._names.push(e), this._node.setAttribute("class", this._names.join(" ")));
  },
  remove: function(e) {
    var t = this._names.indexOf(e);
    t >= 0 && (this._names.splice(t, 1), this._node.setAttribute("class", this._names.join(" ")));
  },
  contains: function(e) {
    return this._names.indexOf(e) >= 0;
  }
};
function vc(e, t) {
  for (var n = Gs(e), o = -1, i = t.length; ++o < i; )
    n.add(t[o]);
}
function mc(e, t) {
  for (var n = Gs(e), o = -1, i = t.length; ++o < i; )
    n.remove(t[o]);
}
function xg(e) {
  return function() {
    vc(this, e);
  };
}
function Sg(e) {
  return function() {
    mc(this, e);
  };
}
function Eg(e, t) {
  return function() {
    (t.apply(this, arguments) ? vc : mc)(this, e);
  };
}
function Cg(e, t) {
  var n = pc(e + "");
  if (arguments.length < 2) {
    for (var o = Gs(this.node()), i = -1, r = n.length; ++i < r; )
      if (!o.contains(n[i]))
        return !1;
    return !0;
  }
  return this.each((typeof t == "function" ? Eg : t ? xg : Sg)(n, t));
}
function Ng() {
  this.textContent = "";
}
function kg(e) {
  return function() {
    this.textContent = e;
  };
}
function Tg(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.textContent = t ?? "";
  };
}
function Mg(e) {
  return arguments.length ? this.each(e == null ? Ng : (typeof e == "function" ? Tg : kg)(e)) : this.node().textContent;
}
function Ig() {
  this.innerHTML = "";
}
function $g(e) {
  return function() {
    this.innerHTML = e;
  };
}
function Pg(e) {
  return function() {
    var t = e.apply(this, arguments);
    this.innerHTML = t ?? "";
  };
}
function Ag(e) {
  return arguments.length ? this.each(e == null ? Ig : (typeof e == "function" ? Pg : $g)(e)) : this.node().innerHTML;
}
function Og() {
  this.nextSibling && this.parentNode.appendChild(this);
}
function Dg() {
  return this.each(Og);
}
function Rg() {
  this.previousSibling && this.parentNode.insertBefore(this, this.parentNode.firstChild);
}
function Vg() {
  return this.each(Rg);
}
function Bg(e) {
  var t = typeof e == "function" ? e : ac(e);
  return this.select(function() {
    return this.appendChild(t.apply(this, arguments));
  });
}
function zg() {
  return null;
}
function Hg(e, t) {
  var n = typeof e == "function" ? e : ac(e), o = t == null ? zg : typeof t == "function" ? t : Us(t);
  return this.select(function() {
    return this.insertBefore(n.apply(this, arguments), o.apply(this, arguments) || null);
  });
}
function Lg() {
  var e = this.parentNode;
  e && e.removeChild(this);
}
function Fg() {
  return this.each(Lg);
}
function Ug() {
  var e = this.cloneNode(!1), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function Gg() {
  var e = this.cloneNode(!0), t = this.parentNode;
  return t ? t.insertBefore(e, this.nextSibling) : e;
}
function Yg(e) {
  return this.select(e ? Gg : Ug);
}
function Wg(e) {
  return arguments.length ? this.property("__data__", e) : this.node().__data__;
}
function Kg(e) {
  return function(t) {
    e.call(this, t, this.__data__);
  };
}
function Xg(e) {
  return e.trim().split(/^|\s+/).map(function(t) {
    var n = "", o = t.indexOf(".");
    return o >= 0 && (n = t.slice(o + 1), t = t.slice(0, o)), { type: t, name: n };
  });
}
function jg(e) {
  return function() {
    var t = this.__on;
    if (t) {
      for (var n = 0, o = -1, i = t.length, r; n < i; ++n)
        r = t[n], (!e.type || r.type === e.type) && r.name === e.name ? this.removeEventListener(r.type, r.listener, r.options) : t[++o] = r;
      ++o ? t.length = o : delete this.__on;
    }
  };
}
function Zg(e, t, n) {
  return function() {
    var o = this.__on, i, r = Kg(t);
    if (o) {
      for (var s = 0, l = o.length; s < l; ++s)
        if ((i = o[s]).type === e.type && i.name === e.name) {
          this.removeEventListener(i.type, i.listener, i.options), this.addEventListener(i.type, i.listener = r, i.options = n), i.value = t;
          return;
        }
    }
    this.addEventListener(e.type, r, n), i = { type: e.type, name: e.name, value: t, listener: r, options: n }, o ? o.push(i) : this.__on = [i];
  };
}
function qg(e, t, n) {
  var o = Xg(e + ""), i, r = o.length, s;
  if (arguments.length < 2) {
    var l = this.node().__on;
    if (l) {
      for (var a = 0, u = l.length, c; a < u; ++a)
        for (i = 0, c = l[a]; i < r; ++i)
          if ((s = o[i]).type === c.type && s.name === c.name)
            return c.value;
    }
    return;
  }
  for (l = t ? Zg : jg, i = 0; i < r; ++i)
    this.each(l(o[i], t, n));
  return this;
}
function yc(e, t, n) {
  var o = hc(e), i = o.CustomEvent;
  typeof i == "function" ? i = new i(t, n) : (i = o.document.createEvent("Event"), n ? (i.initEvent(t, n.bubbles, n.cancelable), i.detail = n.detail) : i.initEvent(t, !1, !1)), e.dispatchEvent(i);
}
function Jg(e, t) {
  return function() {
    return yc(this, e, t);
  };
}
function Qg(e, t) {
  return function() {
    return yc(this, e, t.apply(this, arguments));
  };
}
function ev(e, t) {
  return this.each((typeof t == "function" ? Qg : Jg)(e, t));
}
function* tv() {
  for (var e = this._groups, t = 0, n = e.length; t < n; ++t)
    for (var o = e[t], i = 0, r = o.length, s; i < r; ++i)
      (s = o[i]) && (yield s);
}
var _c = [null];
function bt(e, t) {
  this._groups = e, this._parents = t;
}
function qo() {
  return new bt([[document.documentElement]], _c);
}
function nv() {
  return this;
}
bt.prototype = qo.prototype = {
  constructor: bt,
  select: Tp,
  selectAll: Pp,
  selectChild: Rp,
  selectChildren: Hp,
  filter: Lp,
  data: Kp,
  enter: Fp,
  exit: jp,
  join: Zp,
  merge: qp,
  selection: nv,
  order: Jp,
  sort: Qp,
  call: tg,
  nodes: ng,
  node: og,
  size: ig,
  empty: rg,
  each: sg,
  attr: hg,
  style: mg,
  property: bg,
  classed: Cg,
  text: Mg,
  html: Ag,
  raise: Dg,
  lower: Vg,
  append: Bg,
  insert: Hg,
  remove: Fg,
  clone: Yg,
  datum: Wg,
  on: qg,
  dispatch: ev,
  [Symbol.iterator]: tv
};
function It(e) {
  return typeof e == "string" ? new bt([[document.querySelector(e)]], [document.documentElement]) : new bt([[e]], _c);
}
function ov(e) {
  let t;
  for (; t = e.sourceEvent; )
    e = t;
  return e;
}
function Vt(e, t) {
  if (e = ov(e), t === void 0 && (t = e.currentTarget), t) {
    var n = t.ownerSVGElement || t;
    if (n.createSVGPoint) {
      var o = n.createSVGPoint();
      return o.x = e.clientX, o.y = e.clientY, o = o.matrixTransform(t.getScreenCTM().inverse()), [o.x, o.y];
    }
    if (t.getBoundingClientRect) {
      var i = t.getBoundingClientRect();
      return [e.clientX - i.left - t.clientLeft, e.clientY - i.top - t.clientTop];
    }
  }
  return [e.pageX, e.pageY];
}
const iv = { passive: !1 }, zo = { capture: !0, passive: !1 };
function Fr(e) {
  e.stopImmediatePropagation();
}
function Jn(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function wc(e) {
  var t = e.document.documentElement, n = It(e).on("dragstart.drag", Jn, zo);
  "onselectstart" in t ? n.on("selectstart.drag", Jn, zo) : (t.__noselect = t.style.MozUserSelect, t.style.MozUserSelect = "none");
}
function bc(e, t) {
  var n = e.document.documentElement, o = It(e).on("dragstart.drag", null);
  t && (o.on("click.drag", Jn, zo), setTimeout(function() {
    o.on("click.drag", null);
  }, 0)), "onselectstart" in n ? o.on("selectstart.drag", null) : (n.style.MozUserSelect = n.__noselect, delete n.__noselect);
}
const fi = (e) => () => e;
function fs(e, {
  sourceEvent: t,
  subject: n,
  target: o,
  identifier: i,
  active: r,
  x: s,
  y: l,
  dx: a,
  dy: u,
  dispatch: c
}) {
  Object.defineProperties(this, {
    type: { value: e, enumerable: !0, configurable: !0 },
    sourceEvent: { value: t, enumerable: !0, configurable: !0 },
    subject: { value: n, enumerable: !0, configurable: !0 },
    target: { value: o, enumerable: !0, configurable: !0 },
    identifier: { value: i, enumerable: !0, configurable: !0 },
    active: { value: r, enumerable: !0, configurable: !0 },
    x: { value: s, enumerable: !0, configurable: !0 },
    y: { value: l, enumerable: !0, configurable: !0 },
    dx: { value: a, enumerable: !0, configurable: !0 },
    dy: { value: u, enumerable: !0, configurable: !0 },
    _: { value: c }
  });
}
fs.prototype.on = function() {
  var e = this._.on.apply(this._, arguments);
  return e === this._ ? this : e;
};
function rv(e) {
  return !e.ctrlKey && !e.button;
}
function sv() {
  return this.parentNode;
}
function lv(e, t) {
  return t ?? { x: e.x, y: e.y };
}
function av() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function uv() {
  var e = rv, t = sv, n = lv, o = av, i = {}, r = hr("start", "drag", "end"), s = 0, l, a, u, c, d = 0;
  function v(k) {
    k.on("mousedown.drag", m).filter(o).on("touchstart.drag", I).on("touchmove.drag", P, iv).on("touchend.drag touchcancel.drag", z).style("touch-action", "none").style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  function m(k, Y) {
    if (!(c || !e.call(this, k, Y))) {
      var q = E(this, t.call(this, k, Y), k, Y, "mouse");
      q && (It(k.view).on("mousemove.drag", T, zo).on("mouseup.drag", N, zo), wc(k.view), Fr(k), u = !1, l = k.clientX, a = k.clientY, q("start", k));
    }
  }
  function T(k) {
    if (Jn(k), !u) {
      var Y = k.clientX - l, q = k.clientY - a;
      u = Y * Y + q * q > d;
    }
    i.mouse("drag", k);
  }
  function N(k) {
    It(k.view).on("mousemove.drag mouseup.drag", null), bc(k.view, u), Jn(k), i.mouse("end", k);
  }
  function I(k, Y) {
    if (e.call(this, k, Y)) {
      var q = k.changedTouches, J = t.call(this, k, Y), Z = q.length, se, ee;
      for (se = 0; se < Z; ++se)
        (ee = E(this, J, k, Y, q[se].identifier, q[se])) && (Fr(k), ee("start", k, q[se]));
    }
  }
  function P(k) {
    var Y = k.changedTouches, q = Y.length, J, Z;
    for (J = 0; J < q; ++J)
      (Z = i[Y[J].identifier]) && (Jn(k), Z("drag", k, Y[J]));
  }
  function z(k) {
    var Y = k.changedTouches, q = Y.length, J, Z;
    for (c && clearTimeout(c), c = setTimeout(function() {
      c = null;
    }, 500), J = 0; J < q; ++J)
      (Z = i[Y[J].identifier]) && (Fr(k), Z("end", k, Y[J]));
  }
  function E(k, Y, q, J, Z, se) {
    var ee = r.copy(), j = Vt(se || q, Y), A, ae, M;
    if ((M = n.call(k, new fs("beforestart", {
      sourceEvent: q,
      target: v,
      identifier: Z,
      active: s,
      x: j[0],
      y: j[1],
      dx: 0,
      dy: 0,
      dispatch: ee
    }), J)) != null)
      return A = M.x - j[0] || 0, ae = M.y - j[1] || 0, function G(O, H, L) {
        var Q = j, ne;
        switch (O) {
          case "start":
            i[Z] = G, ne = s++;
            break;
          case "end":
            delete i[Z], --s;
          case "drag":
            j = Vt(L || H, Y), ne = s;
            break;
        }
        ee.call(
          O,
          k,
          new fs(O, {
            sourceEvent: H,
            subject: M,
            target: v,
            identifier: Z,
            active: ne,
            x: j[0] + A,
            y: j[1] + ae,
            dx: j[0] - Q[0],
            dy: j[1] - Q[1],
            dispatch: ee
          }),
          J
        );
      };
  }
  return v.filter = function(k) {
    return arguments.length ? (e = typeof k == "function" ? k : fi(!!k), v) : e;
  }, v.container = function(k) {
    return arguments.length ? (t = typeof k == "function" ? k : fi(k), v) : t;
  }, v.subject = function(k) {
    return arguments.length ? (n = typeof k == "function" ? k : fi(k), v) : n;
  }, v.touchable = function(k) {
    return arguments.length ? (o = typeof k == "function" ? k : fi(!!k), v) : o;
  }, v.on = function() {
    var k = r.on.apply(r, arguments);
    return k === r ? v : k;
  }, v.clickDistance = function(k) {
    return arguments.length ? (d = (k = +k) * k, v) : Math.sqrt(d);
  }, v;
}
function Ys(e, t, n) {
  e.prototype = t.prototype = n, n.constructor = e;
}
function xc(e, t) {
  var n = Object.create(e.prototype);
  for (var o in t)
    n[o] = t[o];
  return n;
}
function Jo() {
}
var Ho = 0.7, Gi = 1 / Ho, Qn = "\\s*([+-]?\\d+)\\s*", Lo = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)\\s*", Ut = "\\s*([+-]?(?:\\d*\\.)?\\d+(?:[eE][+-]?\\d+)?)%\\s*", cv = /^#([0-9a-f]{3,8})$/, dv = new RegExp(`^rgb\\(${Qn},${Qn},${Qn}\\)$`), fv = new RegExp(`^rgb\\(${Ut},${Ut},${Ut}\\)$`), hv = new RegExp(`^rgba\\(${Qn},${Qn},${Qn},${Lo}\\)$`), pv = new RegExp(`^rgba\\(${Ut},${Ut},${Ut},${Lo}\\)$`), gv = new RegExp(`^hsl\\(${Lo},${Ut},${Ut}\\)$`), vv = new RegExp(`^hsla\\(${Lo},${Ut},${Ut},${Lo}\\)$`), na = {
  aliceblue: 15792383,
  antiquewhite: 16444375,
  aqua: 65535,
  aquamarine: 8388564,
  azure: 15794175,
  beige: 16119260,
  bisque: 16770244,
  black: 0,
  blanchedalmond: 16772045,
  blue: 255,
  blueviolet: 9055202,
  brown: 10824234,
  burlywood: 14596231,
  cadetblue: 6266528,
  chartreuse: 8388352,
  chocolate: 13789470,
  coral: 16744272,
  cornflowerblue: 6591981,
  cornsilk: 16775388,
  crimson: 14423100,
  cyan: 65535,
  darkblue: 139,
  darkcyan: 35723,
  darkgoldenrod: 12092939,
  darkgray: 11119017,
  darkgreen: 25600,
  darkgrey: 11119017,
  darkkhaki: 12433259,
  darkmagenta: 9109643,
  darkolivegreen: 5597999,
  darkorange: 16747520,
  darkorchid: 10040012,
  darkred: 9109504,
  darksalmon: 15308410,
  darkseagreen: 9419919,
  darkslateblue: 4734347,
  darkslategray: 3100495,
  darkslategrey: 3100495,
  darkturquoise: 52945,
  darkviolet: 9699539,
  deeppink: 16716947,
  deepskyblue: 49151,
  dimgray: 6908265,
  dimgrey: 6908265,
  dodgerblue: 2003199,
  firebrick: 11674146,
  floralwhite: 16775920,
  forestgreen: 2263842,
  fuchsia: 16711935,
  gainsboro: 14474460,
  ghostwhite: 16316671,
  gold: 16766720,
  goldenrod: 14329120,
  gray: 8421504,
  green: 32768,
  greenyellow: 11403055,
  grey: 8421504,
  honeydew: 15794160,
  hotpink: 16738740,
  indianred: 13458524,
  indigo: 4915330,
  ivory: 16777200,
  khaki: 15787660,
  lavender: 15132410,
  lavenderblush: 16773365,
  lawngreen: 8190976,
  lemonchiffon: 16775885,
  lightblue: 11393254,
  lightcoral: 15761536,
  lightcyan: 14745599,
  lightgoldenrodyellow: 16448210,
  lightgray: 13882323,
  lightgreen: 9498256,
  lightgrey: 13882323,
  lightpink: 16758465,
  lightsalmon: 16752762,
  lightseagreen: 2142890,
  lightskyblue: 8900346,
  lightslategray: 7833753,
  lightslategrey: 7833753,
  lightsteelblue: 11584734,
  lightyellow: 16777184,
  lime: 65280,
  limegreen: 3329330,
  linen: 16445670,
  magenta: 16711935,
  maroon: 8388608,
  mediumaquamarine: 6737322,
  mediumblue: 205,
  mediumorchid: 12211667,
  mediumpurple: 9662683,
  mediumseagreen: 3978097,
  mediumslateblue: 8087790,
  mediumspringgreen: 64154,
  mediumturquoise: 4772300,
  mediumvioletred: 13047173,
  midnightblue: 1644912,
  mintcream: 16121850,
  mistyrose: 16770273,
  moccasin: 16770229,
  navajowhite: 16768685,
  navy: 128,
  oldlace: 16643558,
  olive: 8421376,
  olivedrab: 7048739,
  orange: 16753920,
  orangered: 16729344,
  orchid: 14315734,
  palegoldenrod: 15657130,
  palegreen: 10025880,
  paleturquoise: 11529966,
  palevioletred: 14381203,
  papayawhip: 16773077,
  peachpuff: 16767673,
  peru: 13468991,
  pink: 16761035,
  plum: 14524637,
  powderblue: 11591910,
  purple: 8388736,
  rebeccapurple: 6697881,
  red: 16711680,
  rosybrown: 12357519,
  royalblue: 4286945,
  saddlebrown: 9127187,
  salmon: 16416882,
  sandybrown: 16032864,
  seagreen: 3050327,
  seashell: 16774638,
  sienna: 10506797,
  silver: 12632256,
  skyblue: 8900331,
  slateblue: 6970061,
  slategray: 7372944,
  slategrey: 7372944,
  snow: 16775930,
  springgreen: 65407,
  steelblue: 4620980,
  tan: 13808780,
  teal: 32896,
  thistle: 14204888,
  tomato: 16737095,
  turquoise: 4251856,
  violet: 15631086,
  wheat: 16113331,
  white: 16777215,
  whitesmoke: 16119285,
  yellow: 16776960,
  yellowgreen: 10145074
};
Ys(Jo, Dn, {
  copy(e) {
    return Object.assign(new this.constructor(), this, e);
  },
  displayable() {
    return this.rgb().displayable();
  },
  hex: oa,
  // Deprecated! Use color.formatHex.
  formatHex: oa,
  formatHex8: mv,
  formatHsl: yv,
  formatRgb: ia,
  toString: ia
});
function oa() {
  return this.rgb().formatHex();
}
function mv() {
  return this.rgb().formatHex8();
}
function yv() {
  return Sc(this).formatHsl();
}
function ia() {
  return this.rgb().formatRgb();
}
function Dn(e) {
  var t, n;
  return e = (e + "").trim().toLowerCase(), (t = cv.exec(e)) ? (n = t[1].length, t = parseInt(t[1], 16), n === 6 ? ra(t) : n === 3 ? new _t(t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, (t & 15) << 4 | t & 15, 1) : n === 8 ? hi(t >> 24 & 255, t >> 16 & 255, t >> 8 & 255, (t & 255) / 255) : n === 4 ? hi(t >> 12 & 15 | t >> 8 & 240, t >> 8 & 15 | t >> 4 & 240, t >> 4 & 15 | t & 240, ((t & 15) << 4 | t & 15) / 255) : null) : (t = dv.exec(e)) ? new _t(t[1], t[2], t[3], 1) : (t = fv.exec(e)) ? new _t(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, 1) : (t = hv.exec(e)) ? hi(t[1], t[2], t[3], t[4]) : (t = pv.exec(e)) ? hi(t[1] * 255 / 100, t[2] * 255 / 100, t[3] * 255 / 100, t[4]) : (t = gv.exec(e)) ? aa(t[1], t[2] / 100, t[3] / 100, 1) : (t = vv.exec(e)) ? aa(t[1], t[2] / 100, t[3] / 100, t[4]) : na.hasOwnProperty(e) ? ra(na[e]) : e === "transparent" ? new _t(NaN, NaN, NaN, 0) : null;
}
function ra(e) {
  return new _t(e >> 16 & 255, e >> 8 & 255, e & 255, 1);
}
function hi(e, t, n, o) {
  return o <= 0 && (e = t = n = NaN), new _t(e, t, n, o);
}
function _v(e) {
  return e instanceof Jo || (e = Dn(e)), e ? (e = e.rgb(), new _t(e.r, e.g, e.b, e.opacity)) : new _t();
}
function hs(e, t, n, o) {
  return arguments.length === 1 ? _v(e) : new _t(e, t, n, o ?? 1);
}
function _t(e, t, n, o) {
  this.r = +e, this.g = +t, this.b = +n, this.opacity = +o;
}
Ys(_t, hs, xc(Jo, {
  brighter(e) {
    return e = e == null ? Gi : Math.pow(Gi, e), new _t(this.r * e, this.g * e, this.b * e, this.opacity);
  },
  darker(e) {
    return e = e == null ? Ho : Math.pow(Ho, e), new _t(this.r * e, this.g * e, this.b * e, this.opacity);
  },
  rgb() {
    return this;
  },
  clamp() {
    return new _t(Pn(this.r), Pn(this.g), Pn(this.b), Yi(this.opacity));
  },
  displayable() {
    return -0.5 <= this.r && this.r < 255.5 && -0.5 <= this.g && this.g < 255.5 && -0.5 <= this.b && this.b < 255.5 && 0 <= this.opacity && this.opacity <= 1;
  },
  hex: sa,
  // Deprecated! Use color.formatHex.
  formatHex: sa,
  formatHex8: wv,
  formatRgb: la,
  toString: la
}));
function sa() {
  return `#${In(this.r)}${In(this.g)}${In(this.b)}`;
}
function wv() {
  return `#${In(this.r)}${In(this.g)}${In(this.b)}${In((isNaN(this.opacity) ? 1 : this.opacity) * 255)}`;
}
function la() {
  const e = Yi(this.opacity);
  return `${e === 1 ? "rgb(" : "rgba("}${Pn(this.r)}, ${Pn(this.g)}, ${Pn(this.b)}${e === 1 ? ")" : `, ${e})`}`;
}
function Yi(e) {
  return isNaN(e) ? 1 : Math.max(0, Math.min(1, e));
}
function Pn(e) {
  return Math.max(0, Math.min(255, Math.round(e) || 0));
}
function In(e) {
  return e = Pn(e), (e < 16 ? "0" : "") + e.toString(16);
}
function aa(e, t, n, o) {
  return o <= 0 ? e = t = n = NaN : n <= 0 || n >= 1 ? e = t = NaN : t <= 0 && (e = NaN), new $t(e, t, n, o);
}
function Sc(e) {
  if (e instanceof $t)
    return new $t(e.h, e.s, e.l, e.opacity);
  if (e instanceof Jo || (e = Dn(e)), !e)
    return new $t();
  if (e instanceof $t)
    return e;
  e = e.rgb();
  var t = e.r / 255, n = e.g / 255, o = e.b / 255, i = Math.min(t, n, o), r = Math.max(t, n, o), s = NaN, l = r - i, a = (r + i) / 2;
  return l ? (t === r ? s = (n - o) / l + (n < o) * 6 : n === r ? s = (o - t) / l + 2 : s = (t - n) / l + 4, l /= a < 0.5 ? r + i : 2 - r - i, s *= 60) : l = a > 0 && a < 1 ? 0 : s, new $t(s, l, a, e.opacity);
}
function bv(e, t, n, o) {
  return arguments.length === 1 ? Sc(e) : new $t(e, t, n, o ?? 1);
}
function $t(e, t, n, o) {
  this.h = +e, this.s = +t, this.l = +n, this.opacity = +o;
}
Ys($t, bv, xc(Jo, {
  brighter(e) {
    return e = e == null ? Gi : Math.pow(Gi, e), new $t(this.h, this.s, this.l * e, this.opacity);
  },
  darker(e) {
    return e = e == null ? Ho : Math.pow(Ho, e), new $t(this.h, this.s, this.l * e, this.opacity);
  },
  rgb() {
    var e = this.h % 360 + (this.h < 0) * 360, t = isNaN(e) || isNaN(this.s) ? 0 : this.s, n = this.l, o = n + (n < 0.5 ? n : 1 - n) * t, i = 2 * n - o;
    return new _t(
      Ur(e >= 240 ? e - 240 : e + 120, i, o),
      Ur(e, i, o),
      Ur(e < 120 ? e + 240 : e - 120, i, o),
      this.opacity
    );
  },
  clamp() {
    return new $t(ua(this.h), pi(this.s), pi(this.l), Yi(this.opacity));
  },
  displayable() {
    return (0 <= this.s && this.s <= 1 || isNaN(this.s)) && 0 <= this.l && this.l <= 1 && 0 <= this.opacity && this.opacity <= 1;
  },
  formatHsl() {
    const e = Yi(this.opacity);
    return `${e === 1 ? "hsl(" : "hsla("}${ua(this.h)}, ${pi(this.s) * 100}%, ${pi(this.l) * 100}%${e === 1 ? ")" : `, ${e})`}`;
  }
}));
function ua(e) {
  return e = (e || 0) % 360, e < 0 ? e + 360 : e;
}
function pi(e) {
  return Math.max(0, Math.min(1, e || 0));
}
function Ur(e, t, n) {
  return (e < 60 ? t + (n - t) * e / 60 : e < 180 ? n : e < 240 ? t + (n - t) * (240 - e) / 60 : t) * 255;
}
const Ws = (e) => () => e;
function xv(e, t) {
  return function(n) {
    return e + n * t;
  };
}
function Sv(e, t, n) {
  return e = Math.pow(e, n), t = Math.pow(t, n) - e, n = 1 / n, function(o) {
    return Math.pow(e + o * t, n);
  };
}
function Ev(e) {
  return (e = +e) == 1 ? Ec : function(t, n) {
    return n - t ? Sv(t, n, e) : Ws(isNaN(t) ? n : t);
  };
}
function Ec(e, t) {
  var n = t - e;
  return n ? xv(e, n) : Ws(isNaN(e) ? t : e);
}
const Wi = (function e(t) {
  var n = Ev(t);
  function o(i, r) {
    var s = n((i = hs(i)).r, (r = hs(r)).r), l = n(i.g, r.g), a = n(i.b, r.b), u = Ec(i.opacity, r.opacity);
    return function(c) {
      return i.r = s(c), i.g = l(c), i.b = a(c), i.opacity = u(c), i + "";
    };
  }
  return o.gamma = e, o;
})(1);
function Cv(e, t) {
  t || (t = []);
  var n = e ? Math.min(t.length, e.length) : 0, o = t.slice(), i;
  return function(r) {
    for (i = 0; i < n; ++i)
      o[i] = e[i] * (1 - r) + t[i] * r;
    return o;
  };
}
function Nv(e) {
  return ArrayBuffer.isView(e) && !(e instanceof DataView);
}
function kv(e, t) {
  var n = t ? t.length : 0, o = e ? Math.min(n, e.length) : 0, i = new Array(o), r = new Array(n), s;
  for (s = 0; s < o; ++s)
    i[s] = Mo(e[s], t[s]);
  for (; s < n; ++s)
    r[s] = t[s];
  return function(l) {
    for (s = 0; s < o; ++s)
      r[s] = i[s](l);
    return r;
  };
}
function Tv(e, t) {
  var n = /* @__PURE__ */ new Date();
  return e = +e, t = +t, function(o) {
    return n.setTime(e * (1 - o) + t * o), n;
  };
}
function zt(e, t) {
  return e = +e, t = +t, function(n) {
    return e * (1 - n) + t * n;
  };
}
function Mv(e, t) {
  var n = {}, o = {}, i;
  (e === null || typeof e != "object") && (e = {}), (t === null || typeof t != "object") && (t = {});
  for (i in t)
    i in e ? n[i] = Mo(e[i], t[i]) : o[i] = t[i];
  return function(r) {
    for (i in n)
      o[i] = n[i](r);
    return o;
  };
}
var ps = /[-+]?(?:\d+\.?\d*|\.?\d+)(?:[eE][-+]?\d+)?/g, Gr = new RegExp(ps.source, "g");
function Iv(e) {
  return function() {
    return e;
  };
}
function $v(e) {
  return function(t) {
    return e(t) + "";
  };
}
function Cc(e, t) {
  var n = ps.lastIndex = Gr.lastIndex = 0, o, i, r, s = -1, l = [], a = [];
  for (e = e + "", t = t + ""; (o = ps.exec(e)) && (i = Gr.exec(t)); )
    (r = i.index) > n && (r = t.slice(n, r), l[s] ? l[s] += r : l[++s] = r), (o = o[0]) === (i = i[0]) ? l[s] ? l[s] += i : l[++s] = i : (l[++s] = null, a.push({ i: s, x: zt(o, i) })), n = Gr.lastIndex;
  return n < t.length && (r = t.slice(n), l[s] ? l[s] += r : l[++s] = r), l.length < 2 ? a[0] ? $v(a[0].x) : Iv(t) : (t = a.length, function(u) {
    for (var c = 0, d; c < t; ++c)
      l[(d = a[c]).i] = d.x(u);
    return l.join("");
  });
}
function Mo(e, t) {
  var n = typeof t, o;
  return t == null || n === "boolean" ? Ws(t) : (n === "number" ? zt : n === "string" ? (o = Dn(t)) ? (t = o, Wi) : Cc : t instanceof Dn ? Wi : t instanceof Date ? Tv : Nv(t) ? Cv : Array.isArray(t) ? kv : typeof t.valueOf != "function" && typeof t.toString != "function" || isNaN(t) ? Mv : zt)(e, t);
}
var ca = 180 / Math.PI, gs = {
  translateX: 0,
  translateY: 0,
  rotate: 0,
  skewX: 0,
  scaleX: 1,
  scaleY: 1
};
function Nc(e, t, n, o, i, r) {
  var s, l, a;
  return (s = Math.sqrt(e * e + t * t)) && (e /= s, t /= s), (a = e * n + t * o) && (n -= e * a, o -= t * a), (l = Math.sqrt(n * n + o * o)) && (n /= l, o /= l, a /= l), e * o < t * n && (e = -e, t = -t, a = -a, s = -s), {
    translateX: i,
    translateY: r,
    rotate: Math.atan2(t, e) * ca,
    skewX: Math.atan(a) * ca,
    scaleX: s,
    scaleY: l
  };
}
var gi;
function Pv(e) {
  const t = new (typeof DOMMatrix == "function" ? DOMMatrix : WebKitCSSMatrix)(e + "");
  return t.isIdentity ? gs : Nc(t.a, t.b, t.c, t.d, t.e, t.f);
}
function Av(e) {
  return e == null || (gi || (gi = document.createElementNS("http://www.w3.org/2000/svg", "g")), gi.setAttribute("transform", e), !(e = gi.transform.baseVal.consolidate())) ? gs : (e = e.matrix, Nc(e.a, e.b, e.c, e.d, e.e, e.f));
}
function kc(e, t, n, o) {
  function i(u) {
    return u.length ? u.pop() + " " : "";
  }
  function r(u, c, d, v, m, T) {
    if (u !== d || c !== v) {
      var N = m.push("translate(", null, t, null, n);
      T.push({ i: N - 4, x: zt(u, d) }, { i: N - 2, x: zt(c, v) });
    } else (d || v) && m.push("translate(" + d + t + v + n);
  }
  function s(u, c, d, v) {
    u !== c ? (u - c > 180 ? c += 360 : c - u > 180 && (u += 360), v.push({ i: d.push(i(d) + "rotate(", null, o) - 2, x: zt(u, c) })) : c && d.push(i(d) + "rotate(" + c + o);
  }
  function l(u, c, d, v) {
    u !== c ? v.push({ i: d.push(i(d) + "skewX(", null, o) - 2, x: zt(u, c) }) : c && d.push(i(d) + "skewX(" + c + o);
  }
  function a(u, c, d, v, m, T) {
    if (u !== d || c !== v) {
      var N = m.push(i(m) + "scale(", null, ",", null, ")");
      T.push({ i: N - 4, x: zt(u, d) }, { i: N - 2, x: zt(c, v) });
    } else (d !== 1 || v !== 1) && m.push(i(m) + "scale(" + d + "," + v + ")");
  }
  return function(u, c) {
    var d = [], v = [];
    return u = e(u), c = e(c), r(u.translateX, u.translateY, c.translateX, c.translateY, d, v), s(u.rotate, c.rotate, d, v), l(u.skewX, c.skewX, d, v), a(u.scaleX, u.scaleY, c.scaleX, c.scaleY, d, v), u = c = null, function(m) {
      for (var T = -1, N = v.length, I; ++T < N; )
        d[(I = v[T]).i] = I.x(m);
      return d.join("");
    };
  };
}
var Ov = kc(Pv, "px, ", "px)", "deg)"), Dv = kc(Av, ", ", ")", ")"), Rv = 1e-12;
function da(e) {
  return ((e = Math.exp(e)) + 1 / e) / 2;
}
function Vv(e) {
  return ((e = Math.exp(e)) - 1 / e) / 2;
}
function Bv(e) {
  return ((e = Math.exp(2 * e)) - 1) / (e + 1);
}
const Mi = (function e(t, n, o) {
  function i(r, s) {
    var l = r[0], a = r[1], u = r[2], c = s[0], d = s[1], v = s[2], m = c - l, T = d - a, N = m * m + T * T, I, P;
    if (N < Rv)
      P = Math.log(v / u) / t, I = function(J) {
        return [
          l + J * m,
          a + J * T,
          u * Math.exp(t * J * P)
        ];
      };
    else {
      var z = Math.sqrt(N), E = (v * v - u * u + o * N) / (2 * u * n * z), k = (v * v - u * u - o * N) / (2 * v * n * z), Y = Math.log(Math.sqrt(E * E + 1) - E), q = Math.log(Math.sqrt(k * k + 1) - k);
      P = (q - Y) / t, I = function(J) {
        var Z = J * P, se = da(Y), ee = u / (n * z) * (se * Bv(t * Z + Y) - Vv(Y));
        return [
          l + ee * m,
          a + ee * T,
          u * se / da(t * Z + Y)
        ];
      };
    }
    return I.duration = P * 1e3 * t / Math.SQRT2, I;
  }
  return i.rho = function(r) {
    var s = Math.max(1e-3, +r), l = s * s, a = l * l;
    return e(s, l, a);
  }, i;
})(Math.SQRT2, 2, 4);
var ro = 0, yo = 0, go = 0, Tc = 1e3, Ki, _o, Xi = 0, Rn = 0, gr = 0, Fo = typeof performance == "object" && performance.now ? performance : Date, Mc = typeof window == "object" && window.requestAnimationFrame ? window.requestAnimationFrame.bind(window) : function(e) {
  setTimeout(e, 17);
};
function Ks() {
  return Rn || (Mc(zv), Rn = Fo.now() + gr);
}
function zv() {
  Rn = 0;
}
function ji() {
  this._call = this._time = this._next = null;
}
ji.prototype = Ic.prototype = {
  constructor: ji,
  restart: function(e, t, n) {
    if (typeof e != "function")
      throw new TypeError("callback is not a function");
    n = (n == null ? Ks() : +n) + (t == null ? 0 : +t), !this._next && _o !== this && (_o ? _o._next = this : Ki = this, _o = this), this._call = e, this._time = n, vs();
  },
  stop: function() {
    this._call && (this._call = null, this._time = 1 / 0, vs());
  }
};
function Ic(e, t, n) {
  var o = new ji();
  return o.restart(e, t, n), o;
}
function Hv() {
  Ks(), ++ro;
  for (var e = Ki, t; e; )
    (t = Rn - e._time) >= 0 && e._call.call(void 0, t), e = e._next;
  --ro;
}
function fa() {
  Rn = (Xi = Fo.now()) + gr, ro = yo = 0;
  try {
    Hv();
  } finally {
    ro = 0, Fv(), Rn = 0;
  }
}
function Lv() {
  var e = Fo.now(), t = e - Xi;
  t > Tc && (gr -= t, Xi = e);
}
function Fv() {
  for (var e, t = Ki, n, o = 1 / 0; t; )
    t._call ? (o > t._time && (o = t._time), e = t, t = t._next) : (n = t._next, t._next = null, t = e ? e._next = n : Ki = n);
  _o = e, vs(o);
}
function vs(e) {
  if (!ro) {
    yo && (yo = clearTimeout(yo));
    var t = e - Rn;
    t > 24 ? (e < 1 / 0 && (yo = setTimeout(fa, e - Fo.now() - gr)), go && (go = clearInterval(go))) : (go || (Xi = Fo.now(), go = setInterval(Lv, Tc)), ro = 1, Mc(fa));
  }
}
function ha(e, t, n) {
  var o = new ji();
  return t = t == null ? 0 : +t, o.restart((i) => {
    o.stop(), e(i + t);
  }, t, n), o;
}
var Uv = hr("start", "end", "cancel", "interrupt"), Gv = [], $c = 0, pa = 1, ms = 2, Ii = 3, ga = 4, ys = 5, $i = 6;
function vr(e, t, n, o, i, r) {
  var s = e.__transition;
  if (!s)
    e.__transition = {};
  else if (n in s)
    return;
  Yv(e, n, {
    name: t,
    index: o,
    // For context during callback.
    group: i,
    // For context during callback.
    on: Uv,
    tween: Gv,
    time: r.time,
    delay: r.delay,
    duration: r.duration,
    ease: r.ease,
    timer: null,
    state: $c
  });
}
function Xs(e, t) {
  var n = Ot(e, t);
  if (n.state > $c)
    throw new Error("too late; already scheduled");
  return n;
}
function Wt(e, t) {
  var n = Ot(e, t);
  if (n.state > Ii)
    throw new Error("too late; already running");
  return n;
}
function Ot(e, t) {
  var n = e.__transition;
  if (!n || !(n = n[t]))
    throw new Error("transition not found");
  return n;
}
function Yv(e, t, n) {
  var o = e.__transition, i;
  o[t] = n, n.timer = Ic(r, 0, n.time);
  function r(u) {
    n.state = pa, n.timer.restart(s, n.delay, n.time), n.delay <= u && s(u - n.delay);
  }
  function s(u) {
    var c, d, v, m;
    if (n.state !== pa)
      return a();
    for (c in o)
      if (m = o[c], m.name === n.name) {
        if (m.state === Ii)
          return ha(s);
        m.state === ga ? (m.state = $i, m.timer.stop(), m.on.call("interrupt", e, e.__data__, m.index, m.group), delete o[c]) : +c < t && (m.state = $i, m.timer.stop(), m.on.call("cancel", e, e.__data__, m.index, m.group), delete o[c]);
      }
    if (ha(function() {
      n.state === Ii && (n.state = ga, n.timer.restart(l, n.delay, n.time), l(u));
    }), n.state = ms, n.on.call("start", e, e.__data__, n.index, n.group), n.state === ms) {
      for (n.state = Ii, i = new Array(v = n.tween.length), c = 0, d = -1; c < v; ++c)
        (m = n.tween[c].value.call(e, e.__data__, n.index, n.group)) && (i[++d] = m);
      i.length = d + 1;
    }
  }
  function l(u) {
    for (var c = u < n.duration ? n.ease.call(null, u / n.duration) : (n.timer.restart(a), n.state = ys, 1), d = -1, v = i.length; ++d < v; )
      i[d].call(e, c);
    n.state === ys && (n.on.call("end", e, e.__data__, n.index, n.group), a());
  }
  function a() {
    n.state = $i, n.timer.stop(), delete o[t];
    for (var u in o)
      return;
    delete e.__transition;
  }
}
function Pi(e, t) {
  var n = e.__transition, o, i, r = !0, s;
  if (n) {
    t = t == null ? null : t + "";
    for (s in n) {
      if ((o = n[s]).name !== t) {
        r = !1;
        continue;
      }
      i = o.state > ms && o.state < ys, o.state = $i, o.timer.stop(), o.on.call(i ? "interrupt" : "cancel", e, e.__data__, o.index, o.group), delete n[s];
    }
    r && delete e.__transition;
  }
}
function Wv(e) {
  return this.each(function() {
    Pi(this, e);
  });
}
function Kv(e, t) {
  var n, o;
  return function() {
    var i = Wt(this, e), r = i.tween;
    if (r !== n) {
      o = n = r;
      for (var s = 0, l = o.length; s < l; ++s)
        if (o[s].name === t) {
          o = o.slice(), o.splice(s, 1);
          break;
        }
    }
    i.tween = o;
  };
}
function Xv(e, t, n) {
  var o, i;
  if (typeof n != "function")
    throw new Error();
  return function() {
    var r = Wt(this, e), s = r.tween;
    if (s !== o) {
      i = (o = s).slice();
      for (var l = { name: t, value: n }, a = 0, u = i.length; a < u; ++a)
        if (i[a].name === t) {
          i[a] = l;
          break;
        }
      a === u && i.push(l);
    }
    r.tween = i;
  };
}
function jv(e, t) {
  var n = this._id;
  if (e += "", arguments.length < 2) {
    for (var o = Ot(this.node(), n).tween, i = 0, r = o.length, s; i < r; ++i)
      if ((s = o[i]).name === e)
        return s.value;
    return null;
  }
  return this.each((t == null ? Kv : Xv)(n, e, t));
}
function js(e, t, n) {
  var o = e._id;
  return e.each(function() {
    var i = Wt(this, o);
    (i.value || (i.value = {}))[t] = n.apply(this, arguments);
  }), function(i) {
    return Ot(i, o).value[t];
  };
}
function Pc(e, t) {
  var n;
  return (typeof t == "number" ? zt : t instanceof Dn ? Wi : (n = Dn(t)) ? (t = n, Wi) : Cc)(e, t);
}
function Zv(e) {
  return function() {
    this.removeAttribute(e);
  };
}
function qv(e) {
  return function() {
    this.removeAttributeNS(e.space, e.local);
  };
}
function Jv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttribute(e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function Qv(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = this.getAttributeNS(e.space, e.local);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function em(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttribute(e) : (s = this.getAttribute(e), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function tm(e, t, n) {
  var o, i, r;
  return function() {
    var s, l = n(this), a;
    return l == null ? void this.removeAttributeNS(e.space, e.local) : (s = this.getAttributeNS(e.space, e.local), a = l + "", s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l)));
  };
}
function nm(e, t) {
  var n = pr(e), o = n === "transform" ? Dv : Pc;
  return this.attrTween(e, typeof t == "function" ? (n.local ? tm : em)(n, o, js(this, "attr." + e, t)) : t == null ? (n.local ? qv : Zv)(n) : (n.local ? Qv : Jv)(n, o, t));
}
function om(e, t) {
  return function(n) {
    this.setAttribute(e, t.call(this, n));
  };
}
function im(e, t) {
  return function(n) {
    this.setAttributeNS(e.space, e.local, t.call(this, n));
  };
}
function rm(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && im(e, r)), n;
  }
  return i._value = t, i;
}
function sm(e, t) {
  var n, o;
  function i() {
    var r = t.apply(this, arguments);
    return r !== o && (n = (o = r) && om(e, r)), n;
  }
  return i._value = t, i;
}
function lm(e, t) {
  var n = "attr." + e;
  if (arguments.length < 2)
    return (n = this.tween(n)) && n._value;
  if (t == null)
    return this.tween(n, null);
  if (typeof t != "function")
    throw new Error();
  var o = pr(e);
  return this.tween(n, (o.local ? rm : sm)(o, t));
}
function am(e, t) {
  return function() {
    Xs(this, e).delay = +t.apply(this, arguments);
  };
}
function um(e, t) {
  return t = +t, function() {
    Xs(this, e).delay = t;
  };
}
function cm(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? am : um)(t, e)) : Ot(this.node(), t).delay;
}
function dm(e, t) {
  return function() {
    Wt(this, e).duration = +t.apply(this, arguments);
  };
}
function fm(e, t) {
  return t = +t, function() {
    Wt(this, e).duration = t;
  };
}
function hm(e) {
  var t = this._id;
  return arguments.length ? this.each((typeof e == "function" ? dm : fm)(t, e)) : Ot(this.node(), t).duration;
}
function pm(e, t) {
  if (typeof t != "function")
    throw new Error();
  return function() {
    Wt(this, e).ease = t;
  };
}
function gm(e) {
  var t = this._id;
  return arguments.length ? this.each(pm(t, e)) : Ot(this.node(), t).ease;
}
function vm(e, t) {
  return function() {
    var n = t.apply(this, arguments);
    if (typeof n != "function")
      throw new Error();
    Wt(this, e).ease = n;
  };
}
function mm(e) {
  if (typeof e != "function")
    throw new Error();
  return this.each(vm(this._id, e));
}
function ym(e) {
  typeof e != "function" && (e = cc(e));
  for (var t = this._groups, n = t.length, o = new Array(n), i = 0; i < n; ++i)
    for (var r = t[i], s = r.length, l = o[i] = [], a, u = 0; u < s; ++u)
      (a = r[u]) && e.call(a, a.__data__, u, r) && l.push(a);
  return new un(o, this._parents, this._name, this._id);
}
function _m(e) {
  if (e._id !== this._id)
    throw new Error();
  for (var t = this._groups, n = e._groups, o = t.length, i = n.length, r = Math.min(o, i), s = new Array(o), l = 0; l < r; ++l)
    for (var a = t[l], u = n[l], c = a.length, d = s[l] = new Array(c), v, m = 0; m < c; ++m)
      (v = a[m] || u[m]) && (d[m] = v);
  for (; l < o; ++l)
    s[l] = t[l];
  return new un(s, this._parents, this._name, this._id);
}
function wm(e) {
  return (e + "").trim().split(/^|\s+/).every(function(t) {
    var n = t.indexOf(".");
    return n >= 0 && (t = t.slice(0, n)), !t || t === "start";
  });
}
function bm(e, t, n) {
  var o, i, r = wm(t) ? Xs : Wt;
  return function() {
    var s = r(this, e), l = s.on;
    l !== o && (i = (o = l).copy()).on(t, n), s.on = i;
  };
}
function xm(e, t) {
  var n = this._id;
  return arguments.length < 2 ? Ot(this.node(), n).on.on(e) : this.each(bm(n, e, t));
}
function Sm(e) {
  return function() {
    var t = this.parentNode;
    for (var n in this.__transition)
      if (+n !== e)
        return;
    t && t.removeChild(this);
  };
}
function Em() {
  return this.on("end.remove", Sm(this._id));
}
function Cm(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = Us(e));
  for (var o = this._groups, i = o.length, r = new Array(i), s = 0; s < i; ++s)
    for (var l = o[s], a = l.length, u = r[s] = new Array(a), c, d, v = 0; v < a; ++v)
      (c = l[v]) && (d = e.call(c, c.__data__, v, l)) && ("__data__" in c && (d.__data__ = c.__data__), u[v] = d, vr(u[v], t, n, v, u, Ot(c, n)));
  return new un(r, this._parents, t, n);
}
function Nm(e) {
  var t = this._name, n = this._id;
  typeof e != "function" && (e = uc(e));
  for (var o = this._groups, i = o.length, r = [], s = [], l = 0; l < i; ++l)
    for (var a = o[l], u = a.length, c, d = 0; d < u; ++d)
      if (c = a[d]) {
        for (var v = e.call(c, c.__data__, d, a), m, T = Ot(c, n), N = 0, I = v.length; N < I; ++N)
          (m = v[N]) && vr(m, t, n, N, v, T);
        r.push(v), s.push(c);
      }
  return new un(r, s, t, n);
}
var km = qo.prototype.constructor;
function Tm() {
  return new km(this._groups, this._parents);
}
function Mm(e, t) {
  var n, o, i;
  return function() {
    var r = io(this, e), s = (this.style.removeProperty(e), io(this, e));
    return r === s ? null : r === n && s === o ? i : i = t(n = r, o = s);
  };
}
function Ac(e) {
  return function() {
    this.style.removeProperty(e);
  };
}
function Im(e, t, n) {
  var o, i = n + "", r;
  return function() {
    var s = io(this, e);
    return s === i ? null : s === o ? r : r = t(o = s, n);
  };
}
function $m(e, t, n) {
  var o, i, r;
  return function() {
    var s = io(this, e), l = n(this), a = l + "";
    return l == null && (a = l = (this.style.removeProperty(e), io(this, e))), s === a ? null : s === o && a === i ? r : (i = a, r = t(o = s, l));
  };
}
function Pm(e, t) {
  var n, o, i, r = "style." + t, s = "end." + r, l;
  return function() {
    var a = Wt(this, e), u = a.on, c = a.value[r] == null ? l || (l = Ac(t)) : void 0;
    (u !== n || i !== c) && (o = (n = u).copy()).on(s, i = c), a.on = o;
  };
}
function Am(e, t, n) {
  var o = (e += "") == "transform" ? Ov : Pc;
  return t == null ? this.styleTween(e, Mm(e, o)).on("end.style." + e, Ac(e)) : typeof t == "function" ? this.styleTween(e, $m(e, o, js(this, "style." + e, t))).each(Pm(this._id, e)) : this.styleTween(e, Im(e, o, t), n).on("end.style." + e, null);
}
function Om(e, t, n) {
  return function(o) {
    this.style.setProperty(e, t.call(this, o), n);
  };
}
function Dm(e, t, n) {
  var o, i;
  function r() {
    var s = t.apply(this, arguments);
    return s !== i && (o = (i = s) && Om(e, s, n)), o;
  }
  return r._value = t, r;
}
function Rm(e, t, n) {
  var o = "style." + (e += "");
  if (arguments.length < 2)
    return (o = this.tween(o)) && o._value;
  if (t == null)
    return this.tween(o, null);
  if (typeof t != "function")
    throw new Error();
  return this.tween(o, Dm(e, t, n ?? ""));
}
function Vm(e) {
  return function() {
    this.textContent = e;
  };
}
function Bm(e) {
  return function() {
    var t = e(this);
    this.textContent = t ?? "";
  };
}
function zm(e) {
  return this.tween("text", typeof e == "function" ? Bm(js(this, "text", e)) : Vm(e == null ? "" : e + ""));
}
function Hm(e) {
  return function(t) {
    this.textContent = e.call(this, t);
  };
}
function Lm(e) {
  var t, n;
  function o() {
    var i = e.apply(this, arguments);
    return i !== n && (t = (n = i) && Hm(i)), t;
  }
  return o._value = e, o;
}
function Fm(e) {
  var t = "text";
  if (arguments.length < 1)
    return (t = this.tween(t)) && t._value;
  if (e == null)
    return this.tween(t, null);
  if (typeof e != "function")
    throw new Error();
  return this.tween(t, Lm(e));
}
function Um() {
  for (var e = this._name, t = this._id, n = Oc(), o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      if (a = s[u]) {
        var c = Ot(a, t);
        vr(a, e, n, u, s, {
          time: c.time + c.delay + c.duration,
          delay: 0,
          duration: c.duration,
          ease: c.ease
        });
      }
  return new un(o, this._parents, e, n);
}
function Gm() {
  var e, t, n = this, o = n._id, i = n.size();
  return new Promise(function(r, s) {
    var l = { value: s }, a = { value: function() {
      --i === 0 && r();
    } };
    n.each(function() {
      var u = Wt(this, o), c = u.on;
      c !== e && (t = (e = c).copy(), t._.cancel.push(l), t._.interrupt.push(l), t._.end.push(a)), u.on = t;
    }), i === 0 && r();
  });
}
var Ym = 0;
function un(e, t, n, o) {
  this._groups = e, this._parents = t, this._name = n, this._id = o;
}
function Oc() {
  return ++Ym;
}
var Zt = qo.prototype;
un.prototype = {
  constructor: un,
  select: Cm,
  selectAll: Nm,
  selectChild: Zt.selectChild,
  selectChildren: Zt.selectChildren,
  filter: ym,
  merge: _m,
  selection: Tm,
  transition: Um,
  call: Zt.call,
  nodes: Zt.nodes,
  node: Zt.node,
  size: Zt.size,
  empty: Zt.empty,
  each: Zt.each,
  on: xm,
  attr: nm,
  attrTween: lm,
  style: Am,
  styleTween: Rm,
  text: zm,
  textTween: Fm,
  remove: Em,
  tween: jv,
  delay: cm,
  duration: hm,
  ease: gm,
  easeVarying: mm,
  end: Gm,
  [Symbol.iterator]: Zt[Symbol.iterator]
};
function Wm(e) {
  return ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
}
var Km = {
  time: null,
  // Set on use.
  delay: 0,
  duration: 250,
  ease: Wm
};
function Xm(e, t) {
  for (var n; !(n = e.__transition) || !(n = n[t]); )
    if (!(e = e.parentNode))
      throw new Error(`transition ${t} not found`);
  return n;
}
function jm(e) {
  var t, n;
  e instanceof un ? (t = e._id, e = e._name) : (t = Oc(), (n = Km).time = Ks(), e = e == null ? null : e + "");
  for (var o = this._groups, i = o.length, r = 0; r < i; ++r)
    for (var s = o[r], l = s.length, a, u = 0; u < l; ++u)
      (a = s[u]) && vr(a, e, t, u, s, n || Xm(a, t));
  return new un(o, this._parents, e, t);
}
qo.prototype.interrupt = Wv;
qo.prototype.transition = jm;
const vi = (e) => () => e;
function Zm(e, {
  sourceEvent: t,
  target: n,
  transform: o,
  dispatch: i
}) {
  Object.defineProperties(this, {
    type: { value: e, enumerable: !0, configurable: !0 },
    sourceEvent: { value: t, enumerable: !0, configurable: !0 },
    target: { value: n, enumerable: !0, configurable: !0 },
    transform: { value: o, enumerable: !0, configurable: !0 },
    _: { value: i }
  });
}
function tn(e, t, n) {
  this.k = e, this.x = t, this.y = n;
}
tn.prototype = {
  constructor: tn,
  scale: function(e) {
    return e === 1 ? this : new tn(this.k * e, this.x, this.y);
  },
  translate: function(e, t) {
    return e === 0 & t === 0 ? this : new tn(this.k, this.x + this.k * e, this.y + this.k * t);
  },
  apply: function(e) {
    return [e[0] * this.k + this.x, e[1] * this.k + this.y];
  },
  applyX: function(e) {
    return e * this.k + this.x;
  },
  applyY: function(e) {
    return e * this.k + this.y;
  },
  invert: function(e) {
    return [(e[0] - this.x) / this.k, (e[1] - this.y) / this.k];
  },
  invertX: function(e) {
    return (e - this.x) / this.k;
  },
  invertY: function(e) {
    return (e - this.y) / this.k;
  },
  rescaleX: function(e) {
    return e.copy().domain(e.range().map(this.invertX, this).map(e.invert, e));
  },
  rescaleY: function(e) {
    return e.copy().domain(e.range().map(this.invertY, this).map(e.invert, e));
  },
  toString: function() {
    return "translate(" + this.x + "," + this.y + ") scale(" + this.k + ")";
  }
};
var so = new tn(1, 0, 0);
tn.prototype;
function Yr(e) {
  e.stopImmediatePropagation();
}
function vo(e) {
  e.preventDefault(), e.stopImmediatePropagation();
}
function qm(e) {
  return (!e.ctrlKey || e.type === "wheel") && !e.button;
}
function Jm() {
  var e = this;
  return e instanceof SVGElement ? (e = e.ownerSVGElement || e, e.hasAttribute("viewBox") ? (e = e.viewBox.baseVal, [[e.x, e.y], [e.x + e.width, e.y + e.height]]) : [[0, 0], [e.width.baseVal.value, e.height.baseVal.value]]) : [[0, 0], [e.clientWidth, e.clientHeight]];
}
function va() {
  return this.__zoom || so;
}
function Qm(e) {
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * (e.ctrlKey ? 10 : 1);
}
function ey() {
  return navigator.maxTouchPoints || "ontouchstart" in this;
}
function ty(e, t, n) {
  var o = e.invertX(t[0][0]) - n[0][0], i = e.invertX(t[1][0]) - n[1][0], r = e.invertY(t[0][1]) - n[0][1], s = e.invertY(t[1][1]) - n[1][1];
  return e.translate(
    i > o ? (o + i) / 2 : Math.min(0, o) || Math.max(0, i),
    s > r ? (r + s) / 2 : Math.min(0, r) || Math.max(0, s)
  );
}
function ny() {
  var e = qm, t = Jm, n = ty, o = Qm, i = ey, r = [0, 1 / 0], s = [[-1 / 0, -1 / 0], [1 / 0, 1 / 0]], l = 250, a = Mi, u = hr("start", "zoom", "end"), c, d, v, m = 500, T = 150, N = 0, I = 10;
  function P(M) {
    M.property("__zoom", va).on("wheel.zoom", Z, { passive: !1 }).on("mousedown.zoom", se).on("dblclick.zoom", ee).filter(i).on("touchstart.zoom", j).on("touchmove.zoom", A).on("touchend.zoom touchcancel.zoom", ae).style("-webkit-tap-highlight-color", "rgba(0,0,0,0)");
  }
  P.transform = function(M, G, O, H) {
    var L = M.selection ? M.selection() : M;
    L.property("__zoom", va), M !== L ? Y(M, G, O, H) : L.interrupt().each(function() {
      q(this, arguments).event(H).start().zoom(null, typeof G == "function" ? G.apply(this, arguments) : G).end();
    });
  }, P.scaleBy = function(M, G, O, H) {
    P.scaleTo(M, function() {
      var L = this.__zoom.k, Q = typeof G == "function" ? G.apply(this, arguments) : G;
      return L * Q;
    }, O, H);
  }, P.scaleTo = function(M, G, O, H) {
    P.transform(M, function() {
      var L = t.apply(this, arguments), Q = this.__zoom, ne = O == null ? k(L) : typeof O == "function" ? O.apply(this, arguments) : O, le = Q.invert(ne), fe = typeof G == "function" ? G.apply(this, arguments) : G;
      return n(E(z(Q, fe), ne, le), L, s);
    }, O, H);
  }, P.translateBy = function(M, G, O, H) {
    P.transform(M, function() {
      return n(this.__zoom.translate(
        typeof G == "function" ? G.apply(this, arguments) : G,
        typeof O == "function" ? O.apply(this, arguments) : O
      ), t.apply(this, arguments), s);
    }, null, H);
  }, P.translateTo = function(M, G, O, H, L) {
    P.transform(M, function() {
      var Q = t.apply(this, arguments), ne = this.__zoom, le = H == null ? k(Q) : typeof H == "function" ? H.apply(this, arguments) : H;
      return n(so.translate(le[0], le[1]).scale(ne.k).translate(
        typeof G == "function" ? -G.apply(this, arguments) : -G,
        typeof O == "function" ? -O.apply(this, arguments) : -O
      ), Q, s);
    }, H, L);
  };
  function z(M, G) {
    return G = Math.max(r[0], Math.min(r[1], G)), G === M.k ? M : new tn(G, M.x, M.y);
  }
  function E(M, G, O) {
    var H = G[0] - O[0] * M.k, L = G[1] - O[1] * M.k;
    return H === M.x && L === M.y ? M : new tn(M.k, H, L);
  }
  function k(M) {
    return [(+M[0][0] + +M[1][0]) / 2, (+M[0][1] + +M[1][1]) / 2];
  }
  function Y(M, G, O, H) {
    M.on("start.zoom", function() {
      q(this, arguments).event(H).start();
    }).on("interrupt.zoom end.zoom", function() {
      q(this, arguments).event(H).end();
    }).tween("zoom", function() {
      var L = this, Q = arguments, ne = q(L, Q).event(H), le = t.apply(L, Q), fe = O == null ? k(le) : typeof O == "function" ? O.apply(L, Q) : O, xe = Math.max(le[1][0] - le[0][0], le[1][1] - le[0][1]), Se = L.__zoom, oe = typeof G == "function" ? G.apply(L, Q) : G, ie = a(Se.invert(fe).concat(xe / Se.k), oe.invert(fe).concat(xe / oe.k));
      return function(he) {
        if (he === 1)
          he = oe;
        else {
          var Ce = ie(he), ke = xe / Ce[2];
          he = new tn(ke, fe[0] - Ce[0] * ke, fe[1] - Ce[1] * ke);
        }
        ne.zoom(null, he);
      };
    });
  }
  function q(M, G, O) {
    return !O && M.__zooming || new J(M, G);
  }
  function J(M, G) {
    this.that = M, this.args = G, this.active = 0, this.sourceEvent = null, this.extent = t.apply(M, G), this.taps = 0;
  }
  J.prototype = {
    event: function(M) {
      return M && (this.sourceEvent = M), this;
    },
    start: function() {
      return ++this.active === 1 && (this.that.__zooming = this, this.emit("start")), this;
    },
    zoom: function(M, G) {
      return this.mouse && M !== "mouse" && (this.mouse[1] = G.invert(this.mouse[0])), this.touch0 && M !== "touch" && (this.touch0[1] = G.invert(this.touch0[0])), this.touch1 && M !== "touch" && (this.touch1[1] = G.invert(this.touch1[0])), this.that.__zoom = G, this.emit("zoom"), this;
    },
    end: function() {
      return --this.active === 0 && (delete this.that.__zooming, this.emit("end")), this;
    },
    emit: function(M) {
      var G = It(this.that).datum();
      u.call(
        M,
        this.that,
        new Zm(M, {
          sourceEvent: this.sourceEvent,
          target: P,
          transform: this.that.__zoom,
          dispatch: u
        }),
        G
      );
    }
  };
  function Z(M, ...G) {
    if (!e.apply(this, arguments))
      return;
    var O = q(this, G).event(M), H = this.__zoom, L = Math.max(r[0], Math.min(r[1], H.k * Math.pow(2, o.apply(this, arguments)))), Q = Vt(M);
    if (O.wheel)
      (O.mouse[0][0] !== Q[0] || O.mouse[0][1] !== Q[1]) && (O.mouse[1] = H.invert(O.mouse[0] = Q)), clearTimeout(O.wheel);
    else {
      if (H.k === L)
        return;
      O.mouse = [Q, H.invert(Q)], Pi(this), O.start();
    }
    vo(M), O.wheel = setTimeout(ne, T), O.zoom("mouse", n(E(z(H, L), O.mouse[0], O.mouse[1]), O.extent, s));
    function ne() {
      O.wheel = null, O.end();
    }
  }
  function se(M, ...G) {
    if (v || !e.apply(this, arguments))
      return;
    var O = M.currentTarget, H = q(this, G, !0).event(M), L = It(M.view).on("mousemove.zoom", fe, !0).on("mouseup.zoom", xe, !0), Q = Vt(M, O), ne = M.clientX, le = M.clientY;
    wc(M.view), Yr(M), H.mouse = [Q, this.__zoom.invert(Q)], Pi(this), H.start();
    function fe(Se) {
      if (vo(Se), !H.moved) {
        var oe = Se.clientX - ne, ie = Se.clientY - le;
        H.moved = oe * oe + ie * ie > N;
      }
      H.event(Se).zoom("mouse", n(E(H.that.__zoom, H.mouse[0] = Vt(Se, O), H.mouse[1]), H.extent, s));
    }
    function xe(Se) {
      L.on("mousemove.zoom mouseup.zoom", null), bc(Se.view, H.moved), vo(Se), H.event(Se).end();
    }
  }
  function ee(M, ...G) {
    if (e.apply(this, arguments)) {
      var O = this.__zoom, H = Vt(M.changedTouches ? M.changedTouches[0] : M, this), L = O.invert(H), Q = O.k * (M.shiftKey ? 0.5 : 2), ne = n(E(z(O, Q), H, L), t.apply(this, G), s);
      vo(M), l > 0 ? It(this).transition().duration(l).call(Y, ne, H, M) : It(this).call(P.transform, ne, H, M);
    }
  }
  function j(M, ...G) {
    if (e.apply(this, arguments)) {
      var O = M.touches, H = O.length, L = q(this, G, M.changedTouches.length === H).event(M), Q, ne, le, fe;
      for (Yr(M), ne = 0; ne < H; ++ne)
        le = O[ne], fe = Vt(le, this), fe = [fe, this.__zoom.invert(fe), le.identifier], L.touch0 ? !L.touch1 && L.touch0[2] !== fe[2] && (L.touch1 = fe, L.taps = 0) : (L.touch0 = fe, Q = !0, L.taps = 1 + !!c);
      c && (c = clearTimeout(c)), Q && (L.taps < 2 && (d = fe[0], c = setTimeout(function() {
        c = null;
      }, m)), Pi(this), L.start());
    }
  }
  function A(M, ...G) {
    if (this.__zooming) {
      var O = q(this, G).event(M), H = M.changedTouches, L = H.length, Q, ne, le, fe;
      for (vo(M), Q = 0; Q < L; ++Q)
        ne = H[Q], le = Vt(ne, this), O.touch0 && O.touch0[2] === ne.identifier ? O.touch0[0] = le : O.touch1 && O.touch1[2] === ne.identifier && (O.touch1[0] = le);
      if (ne = O.that.__zoom, O.touch1) {
        var xe = O.touch0[0], Se = O.touch0[1], oe = O.touch1[0], ie = O.touch1[1], he = (he = oe[0] - xe[0]) * he + (he = oe[1] - xe[1]) * he, Ce = (Ce = ie[0] - Se[0]) * Ce + (Ce = ie[1] - Se[1]) * Ce;
        ne = z(ne, Math.sqrt(he / Ce)), le = [(xe[0] + oe[0]) / 2, (xe[1] + oe[1]) / 2], fe = [(Se[0] + ie[0]) / 2, (Se[1] + ie[1]) / 2];
      } else if (O.touch0)
        le = O.touch0[0], fe = O.touch0[1];
      else
        return;
      O.zoom("touch", n(E(ne, le, fe), O.extent, s));
    }
  }
  function ae(M, ...G) {
    if (this.__zooming) {
      var O = q(this, G).event(M), H = M.changedTouches, L = H.length, Q, ne;
      for (Yr(M), v && clearTimeout(v), v = setTimeout(function() {
        v = null;
      }, m), Q = 0; Q < L; ++Q)
        ne = H[Q], O.touch0 && O.touch0[2] === ne.identifier ? delete O.touch0 : O.touch1 && O.touch1[2] === ne.identifier && delete O.touch1;
      if (O.touch1 && !O.touch0 && (O.touch0 = O.touch1, delete O.touch1), O.touch0)
        O.touch0[1] = this.__zoom.invert(O.touch0[0]);
      else if (O.end(), O.taps === 2 && (ne = Vt(ne, this), Math.hypot(d[0] - ne[0], d[1] - ne[1]) < I)) {
        var le = It(this).on("dblclick.zoom");
        le && le.apply(this, arguments);
      }
    }
  }
  return P.wheelDelta = function(M) {
    return arguments.length ? (o = typeof M == "function" ? M : vi(+M), P) : o;
  }, P.filter = function(M) {
    return arguments.length ? (e = typeof M == "function" ? M : vi(!!M), P) : e;
  }, P.touchable = function(M) {
    return arguments.length ? (i = typeof M == "function" ? M : vi(!!M), P) : i;
  }, P.extent = function(M) {
    return arguments.length ? (t = typeof M == "function" ? M : vi([[+M[0][0], +M[0][1]], [+M[1][0], +M[1][1]]]), P) : t;
  }, P.scaleExtent = function(M) {
    return arguments.length ? (r[0] = +M[0], r[1] = +M[1], P) : [r[0], r[1]];
  }, P.translateExtent = function(M) {
    return arguments.length ? (s[0][0] = +M[0][0], s[1][0] = +M[1][0], s[0][1] = +M[0][1], s[1][1] = +M[1][1], P) : [[s[0][0], s[0][1]], [s[1][0], s[1][1]]];
  }, P.constrain = function(M) {
    return arguments.length ? (n = M, P) : n;
  }, P.duration = function(M) {
    return arguments.length ? (l = +M, P) : l;
  }, P.interpolate = function(M) {
    return arguments.length ? (a = M, P) : a;
  }, P.on = function() {
    var M = u.on.apply(u, arguments);
    return M === u ? P : M;
  }, P.clickDistance = function(M) {
    return arguments.length ? (N = (M = +M) * M, P) : Math.sqrt(N);
  }, P.tapDistance = function(M) {
    return arguments.length ? (I = +M, P) : I;
  }, P;
}
var ve = /* @__PURE__ */ ((e) => (e.Left = "left", e.Top = "top", e.Right = "right", e.Bottom = "bottom", e))(ve || {}), Zs = /* @__PURE__ */ ((e) => (e.Partial = "partial", e.Full = "full", e))(Zs || {}), Tn = /* @__PURE__ */ ((e) => (e.Bezier = "default", e.SimpleBezier = "simple-bezier", e.Straight = "straight", e.Step = "step", e.SmoothStep = "smoothstep", e))(Tn || {}), _n = /* @__PURE__ */ ((e) => (e.Strict = "strict", e.Loose = "loose", e))(_n || {}), _s = /* @__PURE__ */ ((e) => (e.Arrow = "arrow", e.ArrowClosed = "arrowclosed", e))(_s || {}), Io = /* @__PURE__ */ ((e) => (e.Free = "free", e.Vertical = "vertical", e.Horizontal = "horizontal", e))(Io || {}), Dc = /* @__PURE__ */ ((e) => (e.TopLeft = "top-left", e.TopCenter = "top-center", e.TopRight = "top-right", e.BottomLeft = "bottom-left", e.BottomCenter = "bottom-center", e.BottomRight = "bottom-right", e))(Dc || {});
const oy = ["INPUT", "SELECT", "TEXTAREA"], iy = typeof document < "u" ? document : null;
function ws(e) {
  var t, n;
  const o = ((n = (t = e.composedPath) == null ? void 0 : t.call(e)) == null ? void 0 : n[0]) || e.target, i = typeof o?.hasAttribute == "function" ? o.hasAttribute("contenteditable") : !1, r = typeof o?.closest == "function" ? o.closest(".nokey") : null;
  return oy.includes(o?.nodeName) || i || !!r;
}
function ry(e) {
  return e.ctrlKey || e.metaKey || e.shiftKey || e.altKey;
}
function ma(e, t, n, o) {
  const i = t.replace("+", `
`).replace(`

`, `
+`).split(`
`).map((s) => s.trim().toLowerCase());
  if (i.length === 1)
    return e.toLowerCase() === t.toLowerCase();
  o || n.add(e.toLowerCase());
  const r = i.every(
    (s, l) => n.has(s) && Array.from(n.values())[l] === i[l]
  );
  return o && n.delete(e.toLowerCase()), r;
}
function sy(e, t) {
  return (n) => {
    if (!n.code && !n.key)
      return !1;
    const o = ly(n.code, e);
    return Array.isArray(e) ? e.some((i) => ma(n[o], i, t, n.type === "keyup")) : ma(n[o], e, t, n.type === "keyup");
  };
}
function ly(e, t) {
  return t.includes(e) ? "code" : "key";
}
function $o(e, t) {
  const n = _e(() => Me(t?.target) ?? iy), o = mn(Me(e) === !0);
  let i = !1;
  const r = /* @__PURE__ */ new Set();
  let s = a(Me(e));
  Ie(
    () => Me(e),
    (u, c) => {
      typeof c == "boolean" && typeof u != "boolean" && l(), s = a(u);
    },
    {
      immediate: !0
    }
  ), lc(["blur", "contextmenu"], l), Ql(
    (...u) => s(...u),
    (u) => {
      var c, d;
      const v = Me(t?.actInsideInputWithModifier) ?? !0, m = Me(t?.preventDefault) ?? !1;
      if (i = ry(u), (!i || i && !v) && ws(u))
        return;
      const N = ((d = (c = u.composedPath) == null ? void 0 : c.call(u)) == null ? void 0 : d[0]) || u.target, I = N?.nodeName === "BUTTON" || N?.nodeName === "A";
      !m && (i || !I) && u.preventDefault(), o.value = !0;
    },
    { eventName: "keydown", target: n }
  ), Ql(
    (...u) => s(...u),
    (u) => {
      const c = Me(t?.actInsideInputWithModifier) ?? !0;
      if (o.value) {
        if ((!i || i && !c) && ws(u))
          return;
        i = !1, o.value = !1;
      }
    },
    { eventName: "keyup", target: n }
  );
  function l() {
    i = !1, r.clear(), o.value = Me(e) === !0;
  }
  function a(u) {
    return u === null ? (l(), () => !1) : typeof u == "boolean" ? (l(), o.value = u, () => !1) : Array.isArray(u) || typeof u == "string" ? sy(u, r) : u;
  }
  return o;
}
const Rc = "vue-flow__node-desc", Vc = "vue-flow__edge-desc", ay = "vue-flow__aria-live", Bc = ["Enter", " ", "Escape"], eo = {
  ArrowUp: { x: 0, y: -1 },
  ArrowDown: { x: 0, y: 1 },
  ArrowLeft: { x: -1, y: 0 },
  ArrowRight: { x: 1, y: 0 }
};
function Zi(e) {
  return {
    ...e.computedPosition || { x: 0, y: 0 },
    width: e.dimensions.width || 0,
    height: e.dimensions.height || 0
  };
}
function qi(e, t) {
  const n = Math.max(0, Math.min(e.x + e.width, t.x + t.width) - Math.max(e.x, t.x)), o = Math.max(0, Math.min(e.y + e.height, t.y + t.height) - Math.max(e.y, t.y));
  return Math.ceil(n * o);
}
function mr(e) {
  return {
    width: e.offsetWidth,
    height: e.offsetHeight
  };
}
function Vn(e, t = 0, n = 1) {
  return Math.min(Math.max(e, t), n);
}
function zc(e, t) {
  return {
    x: Vn(e.x, t[0][0], t[1][0]),
    y: Vn(e.y, t[0][1], t[1][1])
  };
}
function ya(e) {
  const t = e.getRootNode();
  return "elementFromPoint" in t ? t : window.document;
}
function wn(e) {
  return e && typeof e == "object" && "id" in e && "source" in e && "target" in e;
}
function An(e) {
  return e && typeof e == "object" && "id" in e && "position" in e && !wn(e);
}
function wo(e) {
  return An(e) && "computedPosition" in e;
}
function mi(e) {
  return !Number.isNaN(e) && Number.isFinite(e);
}
function uy(e) {
  return mi(e.width) && mi(e.height) && mi(e.x) && mi(e.y);
}
function cy(e, t, n) {
  const o = {
    id: e.id.toString(),
    type: e.type ?? "default",
    dimensions: Eo({
      width: 0,
      height: 0
    }),
    computedPosition: Eo({
      z: 0,
      ...e.position
    }),
    // todo: shouldn't be defined initially, as we want to use handleBounds to check if a node was actually initialized or not
    handleBounds: {
      source: [],
      target: []
    },
    draggable: void 0,
    selectable: void 0,
    connectable: void 0,
    focusable: void 0,
    selected: !1,
    dragging: !1,
    resizing: !1,
    initialized: !1,
    isParent: !1,
    position: {
      x: 0,
      y: 0
    },
    data: Qe(e.data) ? e.data : {},
    events: Eo(Qe(e.events) ? e.events : {})
  };
  return Object.assign(t ?? o, e, { id: e.id.toString(), parentNode: n });
}
function Hc(e, t, n) {
  var o, i;
  const r = {
    id: e.id.toString(),
    type: e.type ?? t?.type ?? "default",
    source: e.source.toString(),
    target: e.target.toString(),
    sourceHandle: (o = e.sourceHandle) == null ? void 0 : o.toString(),
    targetHandle: (i = e.targetHandle) == null ? void 0 : i.toString(),
    updatable: e.updatable ?? n?.updatable,
    selectable: e.selectable ?? n?.selectable,
    focusable: e.focusable ?? n?.focusable,
    data: Qe(e.data) ? e.data : {},
    events: Eo(Qe(e.events) ? e.events : {}),
    label: e.label ?? "",
    interactionWidth: e.interactionWidth ?? n?.interactionWidth,
    ...n ?? {}
  };
  return Object.assign(t ?? r, e, { id: e.id.toString() });
}
function Lc(e, t, n, o) {
  const i = typeof e == "string" ? e : e.id, r = /* @__PURE__ */ new Set(), s = o === "source" ? "target" : "source";
  for (const l of n)
    l[s] === i && r.add(l[o]);
  return t.filter((l) => r.has(l.id));
}
function dy(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return Lc(r, s, l, "target");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => wn(r) && r.source === o).map((r) => n.find((s) => An(s) && s.id === r.target));
}
function fy(...e) {
  if (e.length === 3) {
    const [r, s, l] = e;
    return Lc(r, s, l, "source");
  }
  const [t, n] = e, o = typeof t == "string" ? t : t.id;
  return n.filter((r) => wn(r) && r.target === o).map((r) => n.find((s) => An(s) && s.id === r.source));
}
function Fc({ source: e, sourceHandle: t, target: n, targetHandle: o }) {
  return `vueflow__edge-${e}${t ?? ""}-${n}${o ?? ""}`;
}
function hy(e, t) {
  return t.some(
    (n) => wn(n) && n.source === e.source && n.target === e.target && (n.sourceHandle === e.sourceHandle || !n.sourceHandle && !e.sourceHandle) && (n.targetHandle === e.targetHandle || !n.targetHandle && !e.targetHandle)
  );
}
function Uo({ x: e, y: t }, { x: n, y: o, zoom: i }) {
  return {
    x: e * i + n,
    y: t * i + o
  };
}
function Go({ x: e, y: t }, { x: n, y: o, zoom: i }, r = !1, s = [1, 1]) {
  const l = {
    x: (e - n) / i,
    y: (t - o) / i
  };
  return r ? yr(l, s) : l;
}
function py(e, t) {
  return {
    x: Math.min(e.x, t.x),
    y: Math.min(e.y, t.y),
    x2: Math.max(e.x2, t.x2),
    y2: Math.max(e.y2, t.y2)
  };
}
function Uc({ x: e, y: t, width: n, height: o }) {
  return {
    x: e,
    y: t,
    x2: e + n,
    y2: t + o
  };
}
function gy({ x: e, y: t, x2: n, y2: o }) {
  return {
    x: e,
    y: t,
    width: n - e,
    height: o - t
  };
}
function Gc(e) {
  let t = {
    x: Number.POSITIVE_INFINITY,
    y: Number.POSITIVE_INFINITY,
    x2: Number.NEGATIVE_INFINITY,
    y2: Number.NEGATIVE_INFINITY
  };
  for (let n = 0; n < e.length; n++) {
    const o = e[n];
    t = py(
      t,
      Uc({
        ...o.computedPosition,
        ...o.dimensions
      })
    );
  }
  return gy(t);
}
function Yc(e, t, n = { x: 0, y: 0, zoom: 1 }, o = !1, i = !1) {
  const r = {
    ...Go(t, n),
    width: t.width / n.zoom,
    height: t.height / n.zoom
  }, s = [];
  for (const l of e) {
    const { dimensions: a, selectable: u = !0, hidden: c = !1 } = l, d = a.width ?? l.width ?? null, v = a.height ?? l.height ?? null;
    if (i && !u || c)
      continue;
    const m = qi(r, Zi(l)), T = d === null || v === null, N = o && m > 0, I = (d ?? 0) * (v ?? 0);
    (T || N || m >= I || l.dragging) && s.push(l);
  }
  return s;
}
function Wc(e, t) {
  const n = /* @__PURE__ */ new Set();
  if (typeof e == "string")
    n.add(e);
  else if (e.length >= 1)
    for (const o of e)
      n.add(o.id);
  return t.filter((o) => n.has(o.source) || n.has(o.target));
}
function Un(e, t) {
  if (typeof e == "number")
    return Math.floor((t - t / (1 + e)) * 0.5);
  if (typeof e == "string" && e.endsWith("px")) {
    const n = Number.parseFloat(e);
    if (!Number.isNaN(n))
      return Math.floor(n);
  }
  if (typeof e == "string" && e.endsWith("%")) {
    const n = Number.parseFloat(e);
    if (!Number.isNaN(n))
      return Math.floor(t * n * 0.01);
  }
  return Qo(`The padding value "${e}" is invalid. Please provide a number or a string with a valid unit (px or %).`), 0;
}
function vy(e, t, n) {
  if (typeof e == "string" || typeof e == "number") {
    const o = Un(e, n), i = Un(e, t);
    return {
      top: o,
      right: i,
      bottom: o,
      left: i,
      x: i * 2,
      y: o * 2
    };
  }
  if (typeof e == "object") {
    const o = Un(e.top ?? e.y ?? 0, n), i = Un(e.bottom ?? e.y ?? 0, n), r = Un(e.left ?? e.x ?? 0, t), s = Un(e.right ?? e.x ?? 0, t);
    return { top: o, right: s, bottom: i, left: r, x: r + s, y: o + i };
  }
  return { top: 0, right: 0, bottom: 0, left: 0, x: 0, y: 0 };
}
function my(e, t, n, o, i, r) {
  const { x: s, y: l } = Uo(e, { x: t, y: n, zoom: o }), { x: a, y: u } = Uo(
    { x: e.x + e.width, y: e.y + e.height },
    {
      x: t,
      y: n,
      zoom: o
    }
  ), c = i - a, d = r - u;
  return {
    left: Math.floor(s),
    top: Math.floor(l),
    right: Math.floor(c),
    bottom: Math.floor(d)
  };
}
function _a(e, t, n, o, i, r = 0.1) {
  const s = vy(r, t, n), l = (t - s.x) / e.width, a = (n - s.y) / e.height, u = Math.min(l, a), c = Vn(u, o, i), d = e.x + e.width / 2, v = e.y + e.height / 2, m = t / 2 - d * c, T = n / 2 - v * c, N = my(e, m, T, c, t, n), I = {
    left: Math.min(N.left - s.left, 0),
    top: Math.min(N.top - s.top, 0),
    right: Math.min(N.right - s.right, 0),
    bottom: Math.min(N.bottom - s.bottom, 0)
  };
  return {
    x: m - I.left + I.right,
    y: T - I.top + I.bottom,
    zoom: c
  };
}
function yy(e, t) {
  return {
    x: t.x + e.x,
    y: t.y + e.y,
    z: (e.z > t.z ? e.z : t.z) + 1
  };
}
function Kc(e, t) {
  if (!e.parentNode)
    return !1;
  const n = t.get(e.parentNode);
  return n ? n.selected ? !0 : Kc(n, t) : !1;
}
function Yo(e, t) {
  return typeof e > "u" ? "" : typeof e == "string" ? e : `${t ? `${t}__` : ""}${Object.keys(e).sort().map((o) => `${o}=${e[o]}`).join("&")}`;
}
function wa(e) {
  const t = e.ctrlKey && Ji() ? 10 : 1;
  return -e.deltaY * (e.deltaMode === 1 ? 0.05 : e.deltaMode ? 1 : 2e-3) * t;
}
function ba(e, t, n) {
  return e < t ? Vn(Math.abs(e - t), 1, t) / t : e > n ? -Vn(Math.abs(e - n), 1, t) / t : 0;
}
function Xc(e, t, n = 15, o = 40) {
  const i = ba(e.x, o, t.width - o) * n, r = ba(e.y, o, t.height - o) * n;
  return [i, r];
}
function Wr(e, t) {
  if (t) {
    const n = e.position.x + e.dimensions.width - t.dimensions.width, o = e.position.y + e.dimensions.height - t.dimensions.height;
    if (n > 0 || o > 0 || e.position.x < 0 || e.position.y < 0) {
      let i = {};
      if (typeof t.style == "function" ? i = { ...t.style(t) } : t.style && (i = { ...t.style }), i.width = i.width ?? `${t.dimensions.width}px`, i.height = i.height ?? `${t.dimensions.height}px`, n > 0)
        if (typeof i.width == "string") {
          const r = Number(i.width.replace("px", ""));
          i.width = `${r + n}px`;
        } else
          i.width += n;
      if (o > 0)
        if (typeof i.height == "string") {
          const r = Number(i.height.replace("px", ""));
          i.height = `${r + o}px`;
        } else
          i.height += o;
      if (e.position.x < 0) {
        const r = Math.abs(e.position.x);
        if (t.position.x = t.position.x - r, typeof i.width == "string") {
          const s = Number(i.width.replace("px", ""));
          i.width = `${s + r}px`;
        } else
          i.width += r;
        e.position.x = 0;
      }
      if (e.position.y < 0) {
        const r = Math.abs(e.position.y);
        if (t.position.y = t.position.y - r, typeof i.height == "string") {
          const s = Number(i.height.replace("px", ""));
          i.height = `${s + r}px`;
        } else
          i.height += r;
        e.position.y = 0;
      }
      t.dimensions.width = Number(i.width.toString().replace("px", "")), t.dimensions.height = Number(i.height.toString().replace("px", "")), typeof t.style == "function" ? t.style = (r) => {
        const s = t.style;
        return {
          ...s(r),
          ...i
        };
      } : t.style = {
        ...t.style,
        ...i
      };
    }
  }
}
function xa(e, t) {
  var n, o;
  const i = e.filter((s) => s.type === "add" || s.type === "remove");
  for (const s of i)
    if (s.type === "add")
      t.findIndex((a) => a.id === s.item.id) === -1 && t.push(s.item);
    else if (s.type === "remove") {
      const l = t.findIndex((a) => a.id === s.id);
      l !== -1 && t.splice(l, 1);
    }
  const r = t.map((s) => s.id);
  for (const s of t)
    for (const l of e)
      if (l.id === s.id)
        switch (l.type) {
          case "select":
            s.selected = l.selected;
            break;
          case "position":
            if (wo(s) && (typeof l.position < "u" && (s.position = l.position), typeof l.dragging < "u" && (s.dragging = l.dragging), s.expandParent && s.parentNode)) {
              const a = t[r.indexOf(s.parentNode)];
              a && wo(a) && Wr(s, a);
            }
            break;
          case "dimensions":
            if (wo(s) && (typeof l.dimensions < "u" && (s.dimensions = l.dimensions), typeof l.updateStyle < "u" && l.updateStyle && (s.style = {
              ...s.style || {},
              width: `${(n = l.dimensions) == null ? void 0 : n.width}px`,
              height: `${(o = l.dimensions) == null ? void 0 : o.height}px`
            }), typeof l.resizing < "u" && (s.resizing = l.resizing), s.expandParent && s.parentNode)) {
              const a = t[r.indexOf(s.parentNode)];
              a && wo(a) && (!!a.dimensions.width && !!a.dimensions.height ? Wr(s, a) : mt(() => {
                Wr(s, a);
              }));
            }
            break;
        }
  return t;
}
function fn(e, t) {
  return {
    id: e,
    type: "select",
    selected: t
  };
}
function Sa(e) {
  return {
    item: e,
    type: "add"
  };
}
function Ea(e) {
  return {
    id: e,
    type: "remove"
  };
}
function Ca(e, t, n, o, i) {
  return {
    id: e,
    source: t,
    target: n,
    sourceHandle: o || null,
    targetHandle: i || null,
    type: "remove"
  };
}
function gn(e, t = /* @__PURE__ */ new Set(), n = !1) {
  const o = [];
  for (const [i, r] of e) {
    const s = t.has(i);
    !(r.selected === void 0 && !s) && r.selected !== s && (n && (r.selected = s), o.push(fn(r.id, s)));
  }
  return o;
}
const Na = () => {
};
function de(e) {
  const t = /* @__PURE__ */ new Set();
  let n = Na, o = () => !1;
  const i = () => t.size > 0 || o(), r = (v) => {
    n = v;
  }, s = () => {
    n = Na;
  }, l = (v) => {
    o = v;
  }, a = () => {
    o = () => !1;
  }, u = (v) => {
    t.delete(v);
  };
  return {
    on: (v) => {
      t.add(v);
      const m = () => u(v);
      return Bo(m), { off: m };
    },
    off: u,
    trigger: (v) => {
      const m = [n];
      return i() ? m.push(...t) : e && m.push(e), Promise.allSettled(m.map((T) => T(v)));
    },
    hasListeners: i,
    listeners: t,
    setEmitter: r,
    removeEmitter: s,
    setHasEmitListeners: l,
    removeHasEmitListeners: a
  };
}
function ka(e, t, n) {
  let o = e;
  do {
    if (o && o.matches(t))
      return !0;
    if (o === n)
      return !1;
    o = o.parentElement;
  } while (o);
  return !1;
}
function _y(e, t, n, o) {
  var i, r;
  const s = /* @__PURE__ */ new Map();
  for (const [l, a] of e)
    (a.selected || a.id === o) && (!a.parentNode || !Kc(a, e)) && (a.draggable || t && typeof a.draggable > "u") && e.get(l) && s.set(l, {
      id: a.id,
      position: a.position || { x: 0, y: 0 },
      distance: {
        x: n.x - ((i = a.computedPosition) == null ? void 0 : i.x) || 0,
        y: n.y - ((r = a.computedPosition) == null ? void 0 : r.y) || 0
      },
      from: { x: a.computedPosition.x, y: a.computedPosition.y },
      extent: a.extent,
      parentNode: a.parentNode,
      dimensions: { ...a.dimensions },
      expandParent: a.expandParent
    });
  return Array.from(s.values());
}
function Kr({
  id: e,
  dragItems: t,
  findNode: n
}) {
  const o = [];
  for (const i of t) {
    const r = n(i.id);
    r && o.push(r);
  }
  return [e ? o.find((i) => i.id === e) : o[0], o];
}
function jc(e) {
  if (Array.isArray(e))
    switch (e.length) {
      case 1:
        return [e[0], e[0], e[0], e[0]];
      case 2:
        return [e[0], e[1], e[0], e[1]];
      case 3:
        return [e[0], e[1], e[2], e[1]];
      case 4:
        return e;
      default:
        return [0, 0, 0, 0];
    }
  return [e, e, e, e];
}
function wy(e, t, n) {
  const [o, i, r, s] = typeof e != "string" ? jc(e.padding) : [0, 0, 0, 0];
  return n && typeof n.computedPosition.x < "u" && typeof n.computedPosition.y < "u" && typeof n.dimensions.width < "u" && typeof n.dimensions.height < "u" ? [
    [n.computedPosition.x + s, n.computedPosition.y + o],
    [
      n.computedPosition.x + n.dimensions.width - i,
      n.computedPosition.y + n.dimensions.height - r
    ]
  ] : !1;
}
function by(e, t, n, o) {
  let i = e.extent || n;
  if ((i === "parent" || !Array.isArray(i) && i?.range === "parent") && !e.expandParent)
    if (e.parentNode && o && e.dimensions.width && e.dimensions.height) {
      const r = wy(i, e, o);
      r && (i = r);
    } else
      t(new tt(et.NODE_EXTENT_INVALID, e.id)), i = n;
  else if (Array.isArray(i)) {
    const r = o?.computedPosition.x || 0, s = o?.computedPosition.y || 0;
    i = [
      [i[0][0] + r, i[0][1] + s],
      [i[1][0] + r, i[1][1] + s]
    ];
  } else if (i !== "parent" && i?.range && Array.isArray(i.range)) {
    const [r, s, l, a] = jc(i.padding), u = o?.computedPosition.x || 0, c = o?.computedPosition.y || 0;
    i = [
      [i.range[0][0] + u + a, i.range[0][1] + c + r],
      [i.range[1][0] + u - s, i.range[1][1] + c - l]
    ];
  }
  return i === "parent" ? [
    [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
    [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
  ] : i;
}
function xy({ width: e, height: t }, n) {
  return [n[0], [n[1][0] - (e || 0), n[1][1] - (t || 0)]];
}
function qs(e, t, n, o, i) {
  const r = xy(e.dimensions, by(e, n, o, i)), s = zc(t, r);
  return {
    position: {
      x: s.x - (i?.computedPosition.x || 0),
      y: s.y - (i?.computedPosition.y || 0)
    },
    computedPosition: s
  };
}
function lo(e, t, n = ve.Left, o = !1) {
  const i = (t?.x ?? 0) + e.computedPosition.x, r = (t?.y ?? 0) + e.computedPosition.y, { width: s, height: l } = t ?? Ny(e);
  if (o)
    return { x: i + s / 2, y: r + l / 2 };
  switch (t?.position ?? n) {
    case ve.Top:
      return { x: i + s / 2, y: r };
    case ve.Right:
      return { x: i + s, y: r + l / 2 };
    case ve.Bottom:
      return { x: i + s / 2, y: r + l };
    case ve.Left:
      return { x: i, y: r + l / 2 };
  }
}
function Ta(e, t) {
  return e && (t ? e.find((n) => n.id === t) : e[0]) || null;
}
function Sy({
  sourcePos: e,
  targetPos: t,
  sourceWidth: n,
  sourceHeight: o,
  targetWidth: i,
  targetHeight: r,
  width: s,
  height: l,
  viewport: a
}) {
  const u = {
    x: Math.min(e.x, t.x),
    y: Math.min(e.y, t.y),
    x2: Math.max(e.x + n, t.x + i),
    y2: Math.max(e.y + o, t.y + r)
  };
  u.x === u.x2 && (u.x2 += 1), u.y === u.y2 && (u.y2 += 1);
  const c = Uc({
    x: (0 - a.x) / a.zoom,
    y: (0 - a.y) / a.zoom,
    width: s / a.zoom,
    height: l / a.zoom
  }), d = Math.max(0, Math.min(c.x2, u.x2) - Math.max(c.x, u.x)), v = Math.max(0, Math.min(c.y2, u.y2) - Math.max(c.y, u.y));
  return Math.ceil(d * v) > 0;
}
function Ey(e, t, n = !1) {
  const o = typeof e.zIndex == "number";
  let i = o ? e.zIndex : 0;
  const r = t(e.source), s = t(e.target);
  return !r || !s ? 0 : (n && (i = o ? e.zIndex : Math.max(r.computedPosition.z || 0, s.computedPosition.z || 0)), i);
}
var et = /* @__PURE__ */ ((e) => (e.MISSING_STYLES = "MISSING_STYLES", e.MISSING_VIEWPORT_DIMENSIONS = "MISSING_VIEWPORT_DIMENSIONS", e.NODE_INVALID = "NODE_INVALID", e.NODE_NOT_FOUND = "NODE_NOT_FOUND", e.NODE_MISSING_PARENT = "NODE_MISSING_PARENT", e.NODE_TYPE_MISSING = "NODE_TYPE_MISSING", e.NODE_EXTENT_INVALID = "NODE_EXTENT_INVALID", e.EDGE_INVALID = "EDGE_INVALID", e.EDGE_NOT_FOUND = "EDGE_NOT_FOUND", e.EDGE_SOURCE_MISSING = "EDGE_SOURCE_MISSING", e.EDGE_TARGET_MISSING = "EDGE_TARGET_MISSING", e.EDGE_TYPE_MISSING = "EDGE_TYPE_MISSING", e.EDGE_SOURCE_TARGET_SAME = "EDGE_SOURCE_TARGET_SAME", e.EDGE_SOURCE_TARGET_MISSING = "EDGE_SOURCE_TARGET_MISSING", e.EDGE_ORPHANED = "EDGE_ORPHANED", e.USEVUEFLOW_OPTIONS = "USEVUEFLOW_OPTIONS", e))(et || {});
const Ma = {
  MISSING_STYLES: () => "It seems that you haven't loaded the necessary styles. Please import '@vue-flow/core/dist/style.css' to ensure that the graph is rendered correctly",
  MISSING_VIEWPORT_DIMENSIONS: () => "The Vue Flow parent container needs a width and a height to render the graph",
  NODE_INVALID: (e) => `Node is invalid
Node: ${e}`,
  NODE_NOT_FOUND: (e) => `Node not found
Node: ${e}`,
  NODE_MISSING_PARENT: (e, t) => `Node is missing a parent
Node: ${e}
Parent: ${t}`,
  NODE_TYPE_MISSING: (e) => `Node type is missing
Type: ${e}`,
  NODE_EXTENT_INVALID: (e) => `Only child nodes can use a parent extent
Node: ${e}`,
  EDGE_INVALID: (e) => `An edge needs a source and a target
Edge: ${e}`,
  EDGE_SOURCE_MISSING: (e, t) => `Edge source is missing
Edge: ${e}
Source: ${t}`,
  EDGE_TARGET_MISSING: (e, t) => `Edge target is missing
Edge: ${e}
Target: ${t}`,
  EDGE_TYPE_MISSING: (e) => `Edge type is missing
Type: ${e}`,
  EDGE_SOURCE_TARGET_SAME: (e, t, n) => `Edge source and target are the same
Edge: ${e}
Source: ${t}
Target: ${n}`,
  EDGE_SOURCE_TARGET_MISSING: (e, t, n) => `Edge source or target is missing
Edge: ${e}
Source: ${t}
Target: ${n}`,
  EDGE_ORPHANED: (e) => `Edge was orphaned (suddenly missing source or target) and has been removed
Edge: ${e}`,
  EDGE_NOT_FOUND: (e) => `Edge not found
Edge: ${e}`,
  // deprecation errors
  USEVUEFLOW_OPTIONS: () => "The options parameter is deprecated and will be removed in the next major version. Please use the id parameter instead"
};
class tt extends Error {
  constructor(t, ...n) {
    var o;
    super((o = Ma[t]) == null ? void 0 : o.call(Ma, ...n)), this.name = "VueFlowError", this.code = t, this.args = n;
  }
}
function Js(e) {
  return "clientX" in e;
}
function Cy(e) {
  return "sourceEvent" in e;
}
function Ht(e, t) {
  const n = Js(e);
  let o, i;
  return n ? (o = e.clientX, i = e.clientY) : "touches" in e && e.touches.length > 0 ? (o = e.touches[0].clientX, i = e.touches[0].clientY) : "changedTouches" in e && e.changedTouches.length > 0 ? (o = e.changedTouches[0].clientX, i = e.changedTouches[0].clientY) : (o = 0, i = 0), {
    x: o - (t?.left ?? 0),
    y: i - (t?.top ?? 0)
  };
}
const Ji = () => {
  var e;
  return typeof navigator < "u" && ((e = navigator?.userAgent) == null ? void 0 : e.indexOf("Mac")) >= 0;
};
function Ny(e) {
  var t, n;
  return {
    width: ((t = e.dimensions) == null ? void 0 : t.width) ?? e.width ?? 0,
    height: ((n = e.dimensions) == null ? void 0 : n.height) ?? e.height ?? 0
  };
}
function yr(e, t = [1, 1]) {
  return {
    x: t[0] * Math.round(e.x / t[0]),
    y: t[1] * Math.round(e.y / t[1])
  };
}
const ky = () => !0;
function Xr(e) {
  e?.classList.remove("valid", "connecting", "vue-flow__handle-valid", "vue-flow__handle-connecting");
}
function Ty(e, t, n) {
  const o = [], i = {
    x: e.x - n,
    y: e.y - n,
    width: n * 2,
    height: n * 2
  };
  for (const r of t.values())
    qi(i, Zi(r)) > 0 && o.push(r);
  return o;
}
const My = 250;
function Iy(e, t, n, o) {
  var i, r;
  let s = [], l = Number.POSITIVE_INFINITY;
  const a = Ty(e, n, t + My);
  for (const u of a) {
    const c = [...((i = u.handleBounds) == null ? void 0 : i.source) ?? [], ...((r = u.handleBounds) == null ? void 0 : r.target) ?? []];
    for (const d of c) {
      if (o.nodeId === d.nodeId && o.type === d.type && o.id === d.id)
        continue;
      const { x: v, y: m } = lo(u, d, d.position, !0), T = Math.sqrt((v - e.x) ** 2 + (m - e.y) ** 2);
      T > t || (T < l ? (s = [{ ...d, x: v, y: m }], l = T) : T === l && s.push({ ...d, x: v, y: m }));
    }
  }
  if (!s.length)
    return null;
  if (s.length > 1) {
    const u = o.type === "source" ? "target" : "source";
    return s.find((c) => c.type === u) ?? s[0];
  }
  return s[0];
}
function Ia(e, {
  handle: t,
  connectionMode: n,
  fromNodeId: o,
  fromHandleId: i,
  fromType: r,
  doc: s,
  lib: l,
  flowId: a,
  isValidConnection: u = ky
}, c, d, v, m) {
  const T = r === "target", N = t ? s.querySelector(`.${l}-flow__handle[data-id="${a}-${t?.nodeId}-${t?.id}-${t?.type}"]`) : null, { x: I, y: P } = Ht(e), z = s.elementFromPoint(I, P), E = z?.classList.contains(`${l}-flow__handle`) ? z : N, k = {
    handleDomNode: E,
    isValid: !1,
    connection: null,
    toHandle: null
  };
  if (E) {
    const Y = Zc(void 0, E), q = E.getAttribute("data-nodeid"), J = E.getAttribute("data-handleid"), Z = E.classList.contains("connectable"), se = E.classList.contains("connectableend");
    if (!q || !Y)
      return k;
    const ee = {
      source: T ? q : o,
      sourceHandle: T ? J : i,
      target: T ? o : q,
      targetHandle: T ? i : J
    };
    k.connection = ee;
    const A = Z && se && (n === _n.Strict ? T && Y === "source" || !T && Y === "target" : q !== o || J !== i);
    k.isValid = A && u(ee, {
      nodes: d,
      edges: c,
      sourceNode: v(ee.source),
      targetNode: v(ee.target)
    }), k.toHandle = qc(q, Y, J, m, n, !0);
  }
  return k;
}
function Zc(e, t) {
  return e || (t?.classList.contains("target") ? "target" : t?.classList.contains("source") ? "source" : null);
}
function $y(e, t) {
  let n = null;
  return t ? n = "valid" : e && !t && (n = "invalid"), n;
}
function Py(e, t) {
  let n = null;
  return t ? n = !0 : e && !t && (n = !1), n;
}
function qc(e, t, n, o, i, r = !1) {
  var s, l, a;
  const u = o.get(e);
  if (!u)
    return null;
  const c = i === _n.Strict ? (s = u.handleBounds) == null ? void 0 : s[t] : [...((l = u.handleBounds) == null ? void 0 : l.source) ?? [], ...((a = u.handleBounds) == null ? void 0 : a.target) ?? []], d = (n ? c?.find((v) => v.id === n) : c?.[0]) ?? null;
  return d && r ? { ...d, ...lo(u, d, d.position, !0) } : d;
}
const bs = {
  [ve.Left]: ve.Right,
  [ve.Right]: ve.Left,
  [ve.Top]: ve.Bottom,
  [ve.Bottom]: ve.Top
}, Ay = ["production", "prod"];
function Qo(e, ...t) {
  Jc() && console.warn(`[Vue Flow]: ${e}`, ...t);
}
function Jc() {
  return !Ay.includes("production");
}
function $a(e, t, n, o, i) {
  const r = t.querySelectorAll(`.vue-flow__handle.${e}`);
  return r?.length ? Array.from(r).map((s) => {
    const l = s.getBoundingClientRect();
    return {
      id: s.getAttribute("data-handleid"),
      type: e,
      nodeId: i,
      position: s.getAttribute("data-handlepos"),
      x: (l.left - n.left) / o,
      y: (l.top - n.top) / o,
      ...mr(s)
    };
  }) : null;
}
function xs(e, t, n, o, i, r = !1, s) {
  i.value = !1, e.selected ? (r || e.selected && t) && (o([e]), mt(() => {
    s.blur();
  })) : n([e]);
}
function Qe(e) {
  return typeof ue(e) < "u";
}
function Oy(e, t, n, o) {
  if (!e || !e.source || !e.target)
    return n(new tt(et.EDGE_INVALID, e?.id ?? "[ID UNKNOWN]")), !1;
  let i;
  return wn(e) ? i = e : i = {
    ...e,
    id: Fc(e)
  }, i = Hc(i, void 0, o), hy(i, t) ? !1 : i;
}
function Dy(e, t, n, o, i) {
  if (!t.source || !t.target)
    return i(new tt(et.EDGE_INVALID, e.id)), !1;
  if (!n)
    return i(new tt(et.EDGE_NOT_FOUND, e.id)), !1;
  const { id: r, ...s } = e;
  return {
    ...s,
    id: o ? Fc(t) : r,
    source: t.source,
    target: t.target,
    sourceHandle: t.sourceHandle,
    targetHandle: t.targetHandle
  };
}
function Pa(e, t, n) {
  const o = {}, i = [];
  for (let r = 0; r < e.length; ++r) {
    const s = e[r];
    if (!An(s)) {
      n(
        new tt(et.NODE_INVALID, s?.id) || `[ID UNKNOWN|INDEX ${r}]`
      );
      continue;
    }
    const l = cy(s, t(s.id), s.parentNode);
    s.parentNode && (o[s.parentNode] = !0), i[r] = l;
  }
  for (const r of i) {
    const s = t(r.parentNode) || i.find((l) => l.id === r.parentNode);
    r.parentNode && !s && n(new tt(et.NODE_MISSING_PARENT, r.id, r.parentNode)), (r.parentNode || o[r.id]) && (o[r.id] && (r.isParent = !0), s && (s.isParent = !0));
  }
  return i;
}
function Aa(e, t, n, o, i, r) {
  let s = i;
  const l = o.get(s) || /* @__PURE__ */ new Map();
  o.set(s, l.set(n, t)), s = `${i}-${e}`;
  const a = o.get(s) || /* @__PURE__ */ new Map();
  if (o.set(s, a.set(n, t)), r) {
    s = `${i}-${e}-${r}`;
    const u = o.get(s) || /* @__PURE__ */ new Map();
    o.set(s, u.set(n, t));
  }
}
function jr(e, t, n) {
  e.clear();
  for (const o of n) {
    const { source: i, target: r, sourceHandle: s = null, targetHandle: l = null } = o, a = { edgeId: o.id, source: i, target: r, sourceHandle: s, targetHandle: l }, u = `${i}-${s}--${r}-${l}`, c = `${r}-${l}--${i}-${s}`;
    Aa("source", a, c, e, i, s), Aa("target", a, u, e, r, l);
  }
}
function Oa(e, t) {
  if (e.size !== t.size)
    return !1;
  for (const n of e)
    if (!t.has(n))
      return !1;
  return !0;
}
function Zr(e, t, n, o, i, r, s, l) {
  const a = [];
  for (const u of e) {
    const c = wn(u) ? u : Oy(u, l, i, r);
    if (!c)
      continue;
    const d = n(c.source), v = n(c.target);
    if (!d || !v) {
      i(new tt(et.EDGE_SOURCE_TARGET_MISSING, c.id, c.source, c.target));
      continue;
    }
    if (!d) {
      i(new tt(et.EDGE_SOURCE_MISSING, c.id, c.source));
      continue;
    }
    if (!v) {
      i(new tt(et.EDGE_TARGET_MISSING, c.id, c.target));
      continue;
    }
    if (t && !t(c, {
      edges: l,
      nodes: s,
      sourceNode: d,
      targetNode: v
    })) {
      i(new tt(et.EDGE_INVALID, c.id));
      continue;
    }
    const m = o(c.id);
    a.push({
      ...Hc(c, m, r),
      sourceNode: d,
      targetNode: v
    });
  }
  return a;
}
const Da = /* @__PURE__ */ Symbol("vueFlow"), Qc = /* @__PURE__ */ Symbol("nodeId"), ed = /* @__PURE__ */ Symbol("nodeRef"), Ry = /* @__PURE__ */ Symbol("edgeId"), Vy = /* @__PURE__ */ Symbol("edgeRef"), _r = /* @__PURE__ */ Symbol("slots");
function td(e) {
  const {
    vueFlowRef: t,
    snapToGrid: n,
    snapGrid: o,
    noDragClassName: i,
    nodeLookup: r,
    nodeExtent: s,
    nodeDragThreshold: l,
    viewport: a,
    autoPanOnNodeDrag: u,
    autoPanSpeed: c,
    nodesDraggable: d,
    panBy: v,
    findNode: m,
    multiSelectionActive: T,
    nodesSelectionActive: N,
    selectNodesOnDrag: I,
    removeSelectedElements: P,
    addSelectedNodes: z,
    updateNodePositions: E,
    emits: k
  } = Fe(), { onStart: Y, onDrag: q, onStop: J, onClick: Z, el: se, disabled: ee, id: j, selectable: A, dragHandle: ae } = e, M = mn(!1);
  let G = [], O, H = null, L = { x: void 0, y: void 0 }, Q = { x: 0, y: 0 }, ne = null, le = !1, fe = !1, xe = 0, Se = !1;
  const oe = Hy(), ie = ({ x: y, y: S }) => {
    L = { x: y, y: S };
    let f = !1;
    if (G = G.map((h) => {
      const g = { x: y - h.distance.x, y: S - h.distance.y }, { computedPosition: w } = qs(
        h,
        n.value ? yr(g, o.value) : g,
        k.error,
        s.value,
        h.parentNode ? m(h.parentNode) : void 0
      );
      return f = f || h.position.x !== w.x || h.position.y !== w.y, h.position = w, h;
    }), fe = fe || f, !!f && (E(G, !0, !0), M.value = !0, ne)) {
      const [h, g] = Kr({
        id: j,
        dragItems: G,
        findNode: m
      });
      q({ event: ne, node: h, nodes: g });
    }
  }, he = () => {
    if (!H)
      return;
    const [y, S] = Xc(Q, H, c.value);
    if (y !== 0 || S !== 0) {
      const f = {
        x: (L.x ?? 0) - y / a.value.zoom,
        y: (L.y ?? 0) - S / a.value.zoom
      };
      v({ x: y, y: S }) && ie(f);
    }
    xe = requestAnimationFrame(he);
  }, Ce = (y, S) => {
    le = !0;
    const f = m(j);
    !I.value && !T.value && f && (f.selected || P()), f && Me(A) && I.value && xs(
      f,
      T.value,
      z,
      P,
      N,
      !1,
      S
    );
    const h = oe(y.sourceEvent);
    if (L = h, G = _y(r.value, d.value, h, j), G.length) {
      const [g, w] = Kr({
        id: j,
        dragItems: G,
        findNode: m
      });
      Y({ event: y.sourceEvent, node: g, nodes: w });
    }
  }, ke = (y, S) => {
    var f;
    y.sourceEvent.type === "touchmove" && y.sourceEvent.touches.length > 1 || (fe = !1, l.value === 0 && Ce(y, S), L = oe(y.sourceEvent), H = ((f = t.value) == null ? void 0 : f.getBoundingClientRect()) || null, Q = Ht(y.sourceEvent, H));
  }, we = (y, S) => {
    const f = oe(y.sourceEvent);
    if (!Se && le && u.value && (Se = !0, he()), !le) {
      const h = f.xSnapped - (L.x ?? 0), g = f.ySnapped - (L.y ?? 0);
      Math.sqrt(h * h + g * g) > l.value && Ce(y, S);
    }
    (L.x !== f.xSnapped || L.y !== f.ySnapped) && G.length && le && (ne = y.sourceEvent, Q = Ht(y.sourceEvent, H), ie(f));
  }, Te = (y) => {
    let S = !1;
    if (!le && !M.value && !T.value) {
      const f = y.sourceEvent, h = oe(f), g = h.xSnapped - (L.x ?? 0), w = h.ySnapped - (L.y ?? 0), b = Math.sqrt(g * g + w * w);
      b !== 0 && b <= l.value && (Z?.(f), S = !0);
    }
    if (G.length && !S) {
      fe && (E(G, !1, !1), fe = !1);
      const [f, h] = Kr({
        id: j,
        dragItems: G,
        findNode: m
      });
      J({ event: y.sourceEvent, node: f, nodes: h });
    }
    G = [], M.value = !1, Se = !1, le = !1, L = { x: void 0, y: void 0 }, cancelAnimationFrame(xe);
  };
  return Ie([() => Me(ee), se], ([y, S], f, h) => {
    if (S) {
      const g = It(S);
      y || (O = uv().on("start", (w) => ke(w, S)).on("drag", (w) => we(w, S)).on("end", (w) => Te(w)).filter((w) => {
        const b = w.target, V = Me(ae);
        return !w.button && (!i.value || !ka(b, `.${i.value}`, S) && (!V || ka(b, V, S)));
      }), g.call(O)), h(() => {
        g.on(".drag", null), O && (O.on("start", null), O.on("drag", null), O.on("end", null));
      });
    }
  }), M;
}
function By() {
  return {
    doubleClick: de(),
    click: de(),
    mouseEnter: de(),
    mouseMove: de(),
    mouseLeave: de(),
    contextMenu: de(),
    updateStart: de(),
    update: de(),
    updateEnd: de()
  };
}
function zy(e, t) {
  const n = By();
  return n.doubleClick.on((o) => {
    var i, r;
    t.edgeDoubleClick(o), (r = (i = e.events) == null ? void 0 : i.doubleClick) == null || r.call(i, o);
  }), n.click.on((o) => {
    var i, r;
    t.edgeClick(o), (r = (i = e.events) == null ? void 0 : i.click) == null || r.call(i, o);
  }), n.mouseEnter.on((o) => {
    var i, r;
    t.edgeMouseEnter(o), (r = (i = e.events) == null ? void 0 : i.mouseEnter) == null || r.call(i, o);
  }), n.mouseMove.on((o) => {
    var i, r;
    t.edgeMouseMove(o), (r = (i = e.events) == null ? void 0 : i.mouseMove) == null || r.call(i, o);
  }), n.mouseLeave.on((o) => {
    var i, r;
    t.edgeMouseLeave(o), (r = (i = e.events) == null ? void 0 : i.mouseLeave) == null || r.call(i, o);
  }), n.contextMenu.on((o) => {
    var i, r;
    t.edgeContextMenu(o), (r = (i = e.events) == null ? void 0 : i.contextMenu) == null || r.call(i, o);
  }), n.updateStart.on((o) => {
    var i, r;
    t.edgeUpdateStart(o), (r = (i = e.events) == null ? void 0 : i.updateStart) == null || r.call(i, o);
  }), n.update.on((o) => {
    var i, r;
    t.edgeUpdate(o), (r = (i = e.events) == null ? void 0 : i.update) == null || r.call(i, o);
  }), n.updateEnd.on((o) => {
    var i, r;
    t.edgeUpdateEnd(o), (r = (i = e.events) == null ? void 0 : i.updateEnd) == null || r.call(i, o);
  }), Object.entries(n).reduce(
    (o, [i, r]) => (o.emit[i] = r.trigger, o.on[i] = r.on, o),
    { emit: {}, on: {} }
  );
}
function Hy() {
  const { viewport: e, snapGrid: t, snapToGrid: n, vueFlowRef: o } = Fe();
  return (i) => {
    var r;
    const s = ((r = o.value) == null ? void 0 : r.getBoundingClientRect()) ?? { left: 0, top: 0 }, l = Cy(i) ? i.sourceEvent : i, { x: a, y: u } = Ht(l, s), c = Go({ x: a, y: u }, e.value), { x: d, y: v } = n.value ? yr(c, t.value) : c;
    return {
      xSnapped: d,
      ySnapped: v,
      ...c
    };
  };
}
function yi() {
  return !0;
}
function nd({
  handleId: e,
  nodeId: t,
  type: n,
  isValidConnection: o,
  edgeUpdaterType: i,
  onEdgeUpdate: r,
  onEdgeUpdateEnd: s
}) {
  const {
    id: l,
    vueFlowRef: a,
    connectionMode: u,
    connectionRadius: c,
    connectOnClick: d,
    connectionClickStartHandle: v,
    nodesConnectable: m,
    autoPanOnConnect: T,
    autoPanSpeed: N,
    findNode: I,
    panBy: P,
    startConnection: z,
    updateConnection: E,
    endConnection: k,
    emits: Y,
    viewport: q,
    edges: J,
    nodes: Z,
    isValidConnection: se,
    nodeLookup: ee
  } = Fe();
  let j = null, A = !1, ae = null;
  function M(O) {
    var H;
    const L = Me(n) === "target", Q = Js(O), ne = ya(O.target), le = O.currentTarget;
    if (le && (Q && O.button === 0 || !Q)) {
      let fe = function(U) {
        f = Ht(U, Te), ie = Iy(
          Go(f, q.value, !1, [1, 1]),
          c.value,
          ee.value,
          w
        ), h || (g(), h = !0);
        const F = Ia(
          U,
          {
            handle: ie,
            connectionMode: u.value,
            fromNodeId: Me(t),
            fromHandleId: Me(e),
            fromType: L ? "target" : "source",
            isValidConnection: oe,
            doc: ne,
            lib: "vue",
            flowId: l,
            nodeLookup: ee.value
          },
          J.value,
          Z.value,
          I,
          ee.value
        );
        ae = F.handleDomNode, j = F.connection, A = Py(!!ie, F.isValid);
        const X = {
          // from stays the same
          ...D,
          isValid: A,
          to: F.toHandle && A ? Uo({ x: F.toHandle.x, y: F.toHandle.y }, q.value) : f,
          toHandle: F.toHandle,
          toPosition: A && F.toHandle ? F.toHandle.position : bs[w.position],
          toNode: F.toHandle ? ee.value.get(F.toHandle.nodeId) : null
        };
        if (A && ie && D?.toHandle && X.toHandle && D.toHandle.type === X.toHandle.type && D.toHandle.nodeId === X.toHandle.nodeId && D.toHandle.id === X.toHandle.id && D.to.x === X.to.x && D.to.y === X.to.y)
          return;
        const K = ie ?? F.toHandle;
        if (E(
          K && A ? Uo(
            {
              x: K.x,
              y: K.y
            },
            q.value
          ) : f,
          K,
          $y(!!K, A)
        ), D = X, !ie && !A && !ae)
          return Xr(S);
        j && j.source !== j.target && ae && (Xr(S), S = ae, ae.classList.add("connecting", "vue-flow__handle-connecting"), ae.classList.toggle("valid", !!A), ae.classList.toggle("vue-flow__handle-valid", !!A));
      }, xe = function(U) {
        "touches" in U && U.touches.length > 0 || ((ie || ae) && j && A && (r ? r(U, j) : Y.connect(j)), Y.connectEnd(U), i && s?.(U), Xr(S), cancelAnimationFrame(he), k(U), h = !1, A = !1, j = null, ae = null, ne.removeEventListener("mousemove", fe), ne.removeEventListener("mouseup", xe), ne.removeEventListener("touchmove", fe), ne.removeEventListener("touchend", xe));
      };
      const Se = I(Me(t));
      let oe = Me(o) || se.value || yi;
      !oe && Se && (oe = (L ? Se.isValidSourcePos : Se.isValidTargetPos) || yi);
      let ie, he = 0;
      const { x: Ce, y: ke } = Ht(O), we = Zc(Me(i), le), Te = (H = a.value) == null ? void 0 : H.getBoundingClientRect();
      if (!Te || !we)
        return;
      const y = qc(Me(t), we, Me(e), ee.value, u.value);
      if (!y)
        return;
      let S, f = Ht(O, Te), h = !1;
      const g = () => {
        if (!T.value)
          return;
        const [U, F] = Xc(f, Te, N.value);
        P({ x: U, y: F }), he = requestAnimationFrame(g);
      }, w = {
        ...y,
        nodeId: Me(t),
        type: we,
        position: y.position
      }, b = ee.value.get(Me(t)), B = {
        inProgress: !0,
        isValid: null,
        from: lo(b, w, ve.Left, !0),
        fromHandle: w,
        fromPosition: w.position,
        fromNode: b,
        to: f,
        toHandle: null,
        toPosition: bs[w.position],
        toNode: null
      };
      z(
        {
          nodeId: Me(t),
          id: Me(e),
          type: we,
          position: le?.getAttribute("data-handlepos") || ve.Top,
          ...f
        },
        {
          x: Ce - Te.left,
          y: ke - Te.top
        }
      ), Y.connectStart({ event: O, nodeId: Me(t), handleId: Me(e), handleType: we });
      let D = B;
      ne.addEventListener("mousemove", fe), ne.addEventListener("mouseup", xe), ne.addEventListener("touchmove", fe), ne.addEventListener("touchend", xe);
    }
  }
  function G(O) {
    var H, L;
    if (!d.value)
      return;
    const Q = Me(n) === "target";
    if (!v.value) {
      Y.clickConnectStart({ event: O, nodeId: Me(t), handleId: Me(e) }), z(
        {
          nodeId: Me(t),
          type: Me(n),
          id: Me(e),
          position: ve.Top,
          ...Ht(O)
        },
        void 0,
        !0
      );
      return;
    }
    let ne = Me(o) || se.value || yi;
    const le = I(Me(t));
    if (!ne && le && (ne = (Q ? le.isValidSourcePos : le.isValidTargetPos) || yi), le && (typeof le.connectable > "u" ? m.value : le.connectable) === !1)
      return;
    const fe = ya(O.target), xe = Ia(
      O,
      {
        handle: {
          nodeId: Me(t),
          id: Me(e),
          type: Me(n),
          position: ve.Top,
          ...Ht(O)
        },
        connectionMode: u.value,
        fromNodeId: v.value.nodeId,
        fromHandleId: v.value.id ?? null,
        fromType: v.value.type,
        isValidConnection: ne,
        doc: fe,
        lib: "vue",
        flowId: l,
        nodeLookup: ee.value
      },
      J.value,
      Z.value,
      I,
      ee.value
    ), Se = ((H = xe.connection) == null ? void 0 : H.source) === ((L = xe.connection) == null ? void 0 : L.target);
    xe.isValid && xe.connection && !Se && Y.connect(xe.connection), Y.clickConnectEnd(O), k(O, !0);
  }
  return {
    handlePointerDown: M,
    handleClick: G
  };
}
function Ly() {
  return Ft(Qc, "");
}
function od(e) {
  const t = e ?? Ly() ?? "", n = Ft(ed, me(null)), { findNode: o, edges: i, emits: r } = Fe(), s = o(t);
  return s || r.error(new tt(et.NODE_NOT_FOUND, t)), {
    id: t,
    nodeEl: n,
    node: s,
    parentNode: _e(() => o(s.parentNode)),
    connectedEdges: _e(() => Wc([s], i.value))
  };
}
function Fy() {
  return {
    doubleClick: de(),
    click: de(),
    mouseEnter: de(),
    mouseMove: de(),
    mouseLeave: de(),
    contextMenu: de(),
    dragStart: de(),
    drag: de(),
    dragStop: de()
  };
}
function Uy(e, t) {
  const n = Fy();
  return n.doubleClick.on((o) => {
    var i, r;
    t.nodeDoubleClick(o), (r = (i = e.events) == null ? void 0 : i.doubleClick) == null || r.call(i, o);
  }), n.click.on((o) => {
    var i, r;
    t.nodeClick(o), (r = (i = e.events) == null ? void 0 : i.click) == null || r.call(i, o);
  }), n.mouseEnter.on((o) => {
    var i, r;
    t.nodeMouseEnter(o), (r = (i = e.events) == null ? void 0 : i.mouseEnter) == null || r.call(i, o);
  }), n.mouseMove.on((o) => {
    var i, r;
    t.nodeMouseMove(o), (r = (i = e.events) == null ? void 0 : i.mouseMove) == null || r.call(i, o);
  }), n.mouseLeave.on((o) => {
    var i, r;
    t.nodeMouseLeave(o), (r = (i = e.events) == null ? void 0 : i.mouseLeave) == null || r.call(i, o);
  }), n.contextMenu.on((o) => {
    var i, r;
    t.nodeContextMenu(o), (r = (i = e.events) == null ? void 0 : i.contextMenu) == null || r.call(i, o);
  }), n.dragStart.on((o) => {
    var i, r;
    t.nodeDragStart(o), (r = (i = e.events) == null ? void 0 : i.dragStart) == null || r.call(i, o);
  }), n.drag.on((o) => {
    var i, r;
    t.nodeDrag(o), (r = (i = e.events) == null ? void 0 : i.drag) == null || r.call(i, o);
  }), n.dragStop.on((o) => {
    var i, r;
    t.nodeDragStop(o), (r = (i = e.events) == null ? void 0 : i.dragStop) == null || r.call(i, o);
  }), Object.entries(n).reduce(
    (o, [i, r]) => (o.emit[i] = r.trigger, o.on[i] = r.on, o),
    { emit: {}, on: {} }
  );
}
function id() {
  const { getSelectedNodes: e, nodeExtent: t, updateNodePositions: n, findNode: o, snapGrid: i, snapToGrid: r, nodesDraggable: s, emits: l } = Fe();
  return (a, u = !1) => {
    const c = r.value ? i.value[0] : 5, d = r.value ? i.value[1] : 5, v = u ? 4 : 1, m = a.x * c * v, T = a.y * d * v, N = [];
    for (const I of e.value)
      if (I.draggable || s && typeof I.draggable > "u") {
        const P = { x: I.computedPosition.x + m, y: I.computedPosition.y + T }, { position: z } = qs(
          I,
          P,
          l.error,
          t.value,
          I.parentNode ? o(I.parentNode) : void 0
        );
        N.push({
          id: I.id,
          position: z,
          from: I.position,
          distance: { x: a.x, y: a.y },
          dimensions: I.dimensions
        });
      }
    n(N, !0, !1);
  };
}
const _i = 0.1, Gy = (e) => ((e *= 2) <= 1 ? e * e * e : (e -= 2) * e * e + 2) / 2;
function dn() {
  return Qo("Viewport not initialized yet."), Promise.resolve(!1);
}
const Yy = {
  zoomIn: dn,
  zoomOut: dn,
  zoomTo: dn,
  fitView: dn,
  setCenter: dn,
  fitBounds: dn,
  project: (e) => e,
  screenToFlowCoordinate: (e) => e,
  flowToScreenCoordinate: (e) => e,
  setViewport: dn,
  setTransform: dn,
  getViewport: () => ({ x: 0, y: 0, zoom: 1 }),
  getTransform: () => ({ x: 0, y: 0, zoom: 1 }),
  viewportInitialized: !1
};
function Wy(e) {
  function t(o, i) {
    return new Promise((r) => {
      e.d3Selection && e.d3Zoom ? e.d3Zoom.interpolate(i?.interpolate === "linear" ? Mo : Mi).scaleBy(
        qr(e.d3Selection, i?.duration, i?.ease, () => {
          r(!0);
        }),
        o
      ) : r(!1);
    });
  }
  function n(o, i, r, s) {
    return new Promise((l) => {
      var a;
      const { x: u, y: c } = zc({ x: -o, y: -i }, e.translateExtent), d = so.translate(-u, -c).scale(r);
      e.d3Selection && e.d3Zoom ? (a = e.d3Zoom) == null || a.interpolate(s?.interpolate === "linear" ? Mo : Mi).transform(
        qr(e.d3Selection, s?.duration, s?.ease, () => {
          l(!0);
        }),
        d
      ) : l(!1);
    });
  }
  return _e(() => e.d3Zoom && e.d3Selection && e.dimensions.width && e.dimensions.height ? {
    viewportInitialized: !0,
    // todo: allow passing scale as option
    zoomIn: (i) => t(1.2, i),
    zoomOut: (i) => t(1 / 1.2, i),
    zoomTo: (i, r) => new Promise((s) => {
      e.d3Selection && e.d3Zoom ? e.d3Zoom.interpolate(r?.interpolate === "linear" ? Mo : Mi).scaleTo(
        qr(e.d3Selection, r?.duration, r?.ease, () => {
          s(!0);
        }),
        i
      ) : s(!1);
    }),
    setViewport: (i, r) => n(i.x, i.y, i.zoom, r),
    setTransform: (i, r) => n(i.x, i.y, i.zoom, r),
    getViewport: () => ({
      x: e.viewport.x,
      y: e.viewport.y,
      zoom: e.viewport.zoom
    }),
    getTransform: () => ({
      x: e.viewport.x,
      y: e.viewport.y,
      zoom: e.viewport.zoom
    }),
    fitView: (i = {
      padding: _i,
      includeHiddenNodes: !1,
      duration: 0
    }) => {
      var r, s;
      const l = [];
      for (const v of e.nodes)
        v.dimensions.width && v.dimensions.height && (i?.includeHiddenNodes || !v.hidden) && (!((r = i.nodes) != null && r.length) || (s = i.nodes) != null && s.length && i.nodes.includes(v.id)) && l.push(v);
      if (!l.length)
        return Promise.resolve(!1);
      const a = Gc(l), { x: u, y: c, zoom: d } = _a(
        a,
        e.dimensions.width,
        e.dimensions.height,
        i.minZoom ?? e.minZoom,
        i.maxZoom ?? e.maxZoom,
        i.padding ?? _i
      );
      return n(u, c, d, i);
    },
    setCenter: (i, r, s) => {
      const l = typeof s?.zoom < "u" ? s.zoom : e.maxZoom, a = e.dimensions.width / 2 - i * l, u = e.dimensions.height / 2 - r * l;
      return n(a, u, l, s);
    },
    fitBounds: (i, r = { padding: _i }) => {
      const { x: s, y: l, zoom: a } = _a(
        i,
        e.dimensions.width,
        e.dimensions.height,
        e.minZoom,
        e.maxZoom,
        r.padding ?? _i
      );
      return n(s, l, a, r);
    },
    project: (i) => Go(i, e.viewport, e.snapToGrid, e.snapGrid),
    screenToFlowCoordinate: (i) => {
      if (e.vueFlowRef) {
        const { x: r, y: s } = e.vueFlowRef.getBoundingClientRect(), l = {
          x: i.x - r,
          y: i.y - s
        };
        return Go(l, e.viewport, e.snapToGrid, e.snapGrid);
      }
      return { x: 0, y: 0 };
    },
    flowToScreenCoordinate: (i) => {
      if (e.vueFlowRef) {
        const { x: r, y: s } = e.vueFlowRef.getBoundingClientRect(), l = {
          x: i.x + r,
          y: i.y + s
        };
        return Uo(l, e.viewport);
      }
      return { x: 0, y: 0 };
    }
  } : Yy);
}
function qr(e, t = 0, n = Gy, o = () => {
}) {
  const i = typeof t == "number" && t > 0;
  return i || o(), i ? e.transition().duration(t).ease(n).on("end", o) : e;
}
function Ky(e, t, n) {
  const o = eu(!0);
  return o.run(() => {
    const i = () => {
      o.run(() => {
        let N, I, P = !!(n.nodes.value.length || n.edges.value.length);
        N = Fn([e.modelValue, () => {
          var z, E;
          return (E = (z = e.modelValue) == null ? void 0 : z.value) == null ? void 0 : E.length;
        }], ([z]) => {
          z && Array.isArray(z) && (I?.pause(), n.setElements(z), !I && !P && z.length ? P = !0 : I?.resume());
        }), I = Fn(
          [n.nodes, n.edges, () => n.edges.value.length, () => n.nodes.value.length],
          ([z, E]) => {
            var k;
            (k = e.modelValue) != null && k.value && Array.isArray(e.modelValue.value) && (N?.pause(), e.modelValue.value = [...z, ...E], mt(() => {
              N?.resume();
            }));
          },
          { immediate: P }
        ), Si(() => {
          N?.stop(), I?.stop();
        });
      });
    }, r = () => {
      o.run(() => {
        let N, I, P = !!n.nodes.value.length;
        N = Fn([e.nodes, () => {
          var z, E;
          return (E = (z = e.nodes) == null ? void 0 : z.value) == null ? void 0 : E.length;
        }], ([z]) => {
          z && Array.isArray(z) && (I?.pause(), n.setNodes(z), !I && !P && z.length ? P = !0 : I?.resume());
        }), I = Fn(
          [n.nodes, () => n.nodes.value.length],
          ([z]) => {
            var E;
            (E = e.nodes) != null && E.value && Array.isArray(e.nodes.value) && (N?.pause(), e.nodes.value = [...z], mt(() => {
              N?.resume();
            }));
          },
          { immediate: P }
        ), Si(() => {
          N?.stop(), I?.stop();
        });
      });
    }, s = () => {
      o.run(() => {
        let N, I, P = !!n.edges.value.length;
        N = Fn([e.edges, () => {
          var z, E;
          return (E = (z = e.edges) == null ? void 0 : z.value) == null ? void 0 : E.length;
        }], ([z]) => {
          z && Array.isArray(z) && (I?.pause(), n.setEdges(z), !I && !P && z.length ? P = !0 : I?.resume());
        }), I = Fn(
          [n.edges, () => n.edges.value.length],
          ([z]) => {
            var E;
            (E = e.edges) != null && E.value && Array.isArray(e.edges.value) && (N?.pause(), e.edges.value = [...z], mt(() => {
              N?.resume();
            }));
          },
          { immediate: P }
        ), Si(() => {
          N?.stop(), I?.stop();
        });
      });
    }, l = () => {
      o.run(() => {
        Ie(
          () => t.maxZoom,
          () => {
            t.maxZoom && Qe(t.maxZoom) && n.setMaxZoom(t.maxZoom);
          },
          {
            immediate: !0
          }
        );
      });
    }, a = () => {
      o.run(() => {
        Ie(
          () => t.minZoom,
          () => {
            t.minZoom && Qe(t.minZoom) && n.setMinZoom(t.minZoom);
          },
          { immediate: !0 }
        );
      });
    }, u = () => {
      o.run(() => {
        Ie(
          () => t.translateExtent,
          () => {
            t.translateExtent && Qe(t.translateExtent) && n.setTranslateExtent(t.translateExtent);
          },
          {
            immediate: !0
          }
        );
      });
    }, c = () => {
      o.run(() => {
        Ie(
          () => t.nodeExtent,
          () => {
            t.nodeExtent && Qe(t.nodeExtent) && n.setNodeExtent(t.nodeExtent);
          },
          {
            immediate: !0
          }
        );
      });
    }, d = () => {
      o.run(() => {
        Ie(
          () => t.applyDefault,
          () => {
            Qe(t.applyDefault) && (n.applyDefault.value = t.applyDefault);
          },
          {
            immediate: !0
          }
        );
      });
    }, v = () => {
      o.run(() => {
        const N = async (I) => {
          let P = I;
          typeof t.autoConnect == "function" && (P = await t.autoConnect(I)), P !== !1 && n.addEdges([P]);
        };
        Ie(
          () => t.autoConnect,
          () => {
            Qe(t.autoConnect) && (n.autoConnect.value = t.autoConnect);
          },
          { immediate: !0 }
        ), Ie(
          n.autoConnect,
          (I, P, z) => {
            I ? n.onConnect(N) : n.hooks.value.connect.off(N), z(() => {
              n.hooks.value.connect.off(N);
            });
          },
          { immediate: !0 }
        );
      });
    }, m = () => {
      const N = [
        "id",
        "modelValue",
        "translateExtent",
        "nodeExtent",
        "edges",
        "nodes",
        "maxZoom",
        "minZoom",
        "applyDefault",
        "autoConnect"
      ];
      for (const I of Object.keys(t)) {
        const P = I;
        if (!N.includes(P)) {
          const z = Be(() => t[P]), E = n[P];
          qe(E) && o.run(() => {
            Ie(
              z,
              (k) => {
                Qe(k) && (E.value = k);
              },
              { immediate: !0 }
            );
          });
        }
      }
    };
    i(), r(), s(), a(), l(), u(), c(), d(), v(), m();
  }), () => o.stop();
}
function Xy() {
  return {
    edgesChange: de(),
    nodesChange: de(),
    nodeDoubleClick: de(),
    nodeClick: de(),
    nodeMouseEnter: de(),
    nodeMouseMove: de(),
    nodeMouseLeave: de(),
    nodeContextMenu: de(),
    nodeDragStart: de(),
    nodeDrag: de(),
    nodeDragStop: de(),
    nodesInitialized: de(),
    miniMapNodeClick: de(),
    miniMapNodeDoubleClick: de(),
    miniMapNodeMouseEnter: de(),
    miniMapNodeMouseMove: de(),
    miniMapNodeMouseLeave: de(),
    connect: de(),
    connectStart: de(),
    connectEnd: de(),
    clickConnectStart: de(),
    clickConnectEnd: de(),
    paneReady: de(),
    init: de(),
    move: de(),
    moveStart: de(),
    moveEnd: de(),
    selectionDragStart: de(),
    selectionDrag: de(),
    selectionDragStop: de(),
    selectionContextMenu: de(),
    selectionStart: de(),
    selectionEnd: de(),
    viewportChangeStart: de(),
    viewportChange: de(),
    viewportChangeEnd: de(),
    paneScroll: de(),
    paneClick: de(),
    paneContextMenu: de(),
    paneMouseEnter: de(),
    paneMouseMove: de(),
    paneMouseLeave: de(),
    edgeContextMenu: de(),
    edgeMouseEnter: de(),
    edgeMouseMove: de(),
    edgeMouseLeave: de(),
    edgeDoubleClick: de(),
    edgeClick: de(),
    edgeUpdateStart: de(),
    edgeUpdate: de(),
    edgeUpdateEnd: de(),
    updateNodeInternals: de(),
    error: de((e) => Qo(e.message))
  };
}
function jy(e, t) {
  const n = xn();
  Mu(() => {
    for (const [i, r] of Object.entries(t.value)) {
      const s = (l) => {
        e(i, l);
      };
      r.setEmitter(s), Bo(r.removeEmitter), r.setHasEmitListeners(() => o(i)), Bo(r.removeHasEmitListeners);
    }
  });
  function o(i) {
    var r;
    const s = Zy(i);
    return !!((r = n?.vnode.props) == null ? void 0 : r[s]);
  }
}
function Zy(e) {
  const [t, ...n] = e.split(":");
  return `on${t.replace(/(?:^|-)(\w)/g, (i, r) => r.toUpperCase())}${n.length ? `:${n.join(":")}` : ""}`;
}
function rd() {
  return {
    vueFlowRef: null,
    viewportRef: null,
    nodes: [],
    edges: [],
    connectionLookup: /* @__PURE__ */ new Map(),
    nodeTypes: {},
    edgeTypes: {},
    initialized: !1,
    dimensions: {
      width: 0,
      height: 0
    },
    viewport: { x: 0, y: 0, zoom: 1 },
    d3Zoom: null,
    d3Selection: null,
    d3ZoomHandler: null,
    minZoom: 0.5,
    maxZoom: 2,
    translateExtent: [
      [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
      [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
    ],
    nodeExtent: [
      [Number.NEGATIVE_INFINITY, Number.NEGATIVE_INFINITY],
      [Number.POSITIVE_INFINITY, Number.POSITIVE_INFINITY]
    ],
    selectionMode: Zs.Full,
    paneDragging: !1,
    preventScrolling: !0,
    zoomOnScroll: !0,
    zoomOnPinch: !0,
    zoomOnDoubleClick: !0,
    panOnScroll: !1,
    panOnScrollSpeed: 0.5,
    panOnScrollMode: Io.Free,
    paneClickDistance: 0,
    panOnDrag: !0,
    edgeUpdaterRadius: 10,
    onlyRenderVisibleElements: !1,
    defaultViewport: { x: 0, y: 0, zoom: 1 },
    nodesSelectionActive: !1,
    userSelectionActive: !1,
    userSelectionRect: null,
    defaultMarkerColor: "#b1b1b7",
    connectionLineStyle: {},
    connectionLineType: null,
    connectionLineOptions: {
      type: Tn.Bezier,
      style: {}
    },
    connectionMode: _n.Loose,
    connectionStartHandle: null,
    connectionEndHandle: null,
    connectionClickStartHandle: null,
    connectionPosition: { x: Number.NaN, y: Number.NaN },
    connectionRadius: 20,
    connectOnClick: !0,
    connectionStatus: null,
    isValidConnection: null,
    snapGrid: [15, 15],
    snapToGrid: !1,
    edgesUpdatable: !1,
    edgesFocusable: !0,
    nodesFocusable: !0,
    nodesConnectable: !0,
    nodesDraggable: !0,
    nodeDragThreshold: 1,
    elementsSelectable: !0,
    selectNodesOnDrag: !0,
    multiSelectionActive: !1,
    selectionKeyCode: "Shift",
    multiSelectionKeyCode: Ji() ? "Meta" : "Control",
    zoomActivationKeyCode: Ji() ? "Meta" : "Control",
    deleteKeyCode: "Backspace",
    panActivationKeyCode: "Space",
    hooks: Xy(),
    applyDefault: !0,
    autoConnect: !1,
    fitViewOnInit: !1,
    fitViewOnInitDone: !1,
    noDragClassName: "nodrag",
    noWheelClassName: "nowheel",
    noPanClassName: "nopan",
    defaultEdgeOptions: void 0,
    elevateEdgesOnSelect: !1,
    elevateNodesOnSelect: !0,
    autoPanOnNodeDrag: !0,
    autoPanOnConnect: !0,
    autoPanSpeed: 15,
    disableKeyboardA11y: !1,
    ariaLiveMessage: ""
  };
}
const qy = [
  "id",
  "vueFlowRef",
  "viewportRef",
  "initialized",
  "modelValue",
  "nodes",
  "edges",
  "maxZoom",
  "minZoom",
  "translateExtent",
  "hooks",
  "defaultEdgeOptions"
];
function Jy(e, t, n) {
  const o = Wy(e), i = (f) => {
    const h = f ?? [];
    e.hooks.updateNodeInternals.trigger(h);
  }, r = (f) => fy(f, e.nodes, e.edges), s = (f) => dy(f, e.nodes, e.edges), l = (f) => Wc(f, e.edges), a = ({ id: f, type: h, nodeId: g }) => {
    var w;
    const b = f ? `-${h}-${f}` : `-${h}`;
    return Array.from(((w = e.connectionLookup.get(`${g}${b}`)) == null ? void 0 : w.values()) ?? []);
  }, u = (f) => {
    if (f)
      return t.value.get(f);
  }, c = (f) => {
    if (f)
      return n.value.get(f);
  }, d = (f, h, g) => {
    var w, b;
    const V = [];
    for (const B of f) {
      const D = {
        id: B.id,
        type: "position",
        dragging: g,
        from: B.from
      };
      if (h && (D.position = B.position, B.parentNode)) {
        const U = u(B.parentNode);
        D.position = {
          x: D.position.x - (((w = U?.computedPosition) == null ? void 0 : w.x) ?? 0),
          y: D.position.y - (((b = U?.computedPosition) == null ? void 0 : b.y) ?? 0)
        };
      }
      V.push(D);
    }
    V?.length && e.hooks.nodesChange.trigger(V);
  }, v = (f) => {
    if (!e.vueFlowRef)
      return;
    const h = e.vueFlowRef.querySelector(".vue-flow__transformationpane");
    if (!h)
      return;
    const g = window.getComputedStyle(h), { m22: w } = new window.DOMMatrixReadOnly(g.transform), b = [];
    for (const V of f) {
      const B = V, D = u(B.id);
      if (D) {
        const U = mr(B.nodeElement);
        if (!!(U.width && U.height && (D.dimensions.width !== U.width || D.dimensions.height !== U.height || B.forceUpdate))) {
          const X = B.nodeElement.getBoundingClientRect();
          D.dimensions = U, D.handleBounds.source = $a("source", B.nodeElement, X, w, D.id), D.handleBounds.target = $a("target", B.nodeElement, X, w, D.id), b.push({
            id: D.id,
            type: "dimensions",
            dimensions: U
          });
        }
      }
    }
    !e.fitViewOnInitDone && e.fitViewOnInit && o.value.fitView().then(() => {
      e.fitViewOnInitDone = !0;
    }), b.length && e.hooks.nodesChange.trigger(b);
  }, m = (f, h) => {
    const g = /* @__PURE__ */ new Set(), w = /* @__PURE__ */ new Set();
    for (const B of f)
      An(B) ? g.add(B.id) : wn(B) && w.add(B.id);
    const b = gn(t.value, g, !0), V = gn(n.value, w);
    if (e.multiSelectionActive) {
      for (const B of g)
        b.push(fn(B, h));
      for (const B of w)
        V.push(fn(B, h));
    }
    b.length && e.hooks.nodesChange.trigger(b), V.length && e.hooks.edgesChange.trigger(V);
  }, T = (f) => {
    if (e.multiSelectionActive) {
      const h = f.map((g) => fn(g.id, !0));
      e.hooks.nodesChange.trigger(h);
      return;
    }
    e.hooks.nodesChange.trigger(gn(t.value, new Set(f.map((h) => h.id)), !0)), e.hooks.edgesChange.trigger(gn(n.value));
  }, N = (f) => {
    if (e.multiSelectionActive) {
      const h = f.map((g) => fn(g.id, !0));
      e.hooks.edgesChange.trigger(h);
      return;
    }
    e.hooks.edgesChange.trigger(gn(n.value, new Set(f.map((h) => h.id)))), e.hooks.nodesChange.trigger(gn(t.value, /* @__PURE__ */ new Set(), !0));
  }, I = (f) => {
    m(f, !0);
  }, P = (f) => {
    const g = (f || e.nodes).map((w) => (w.selected = !1, fn(w.id, !1)));
    e.hooks.nodesChange.trigger(g);
  }, z = (f) => {
    const g = (f || e.edges).map((w) => (w.selected = !1, fn(w.id, !1)));
    e.hooks.edgesChange.trigger(g);
  }, E = (f) => {
    if (!f || !f.length)
      return m([], !1);
    const h = f.reduce(
      (g, w) => {
        const b = fn(w.id, !1);
        return An(w) ? g.nodes.push(b) : g.edges.push(b), g;
      },
      { nodes: [], edges: [] }
    );
    h.nodes.length && e.hooks.nodesChange.trigger(h.nodes), h.edges.length && e.hooks.edgesChange.trigger(h.edges);
  }, k = (f) => {
    var h;
    (h = e.d3Zoom) == null || h.scaleExtent([f, e.maxZoom]), e.minZoom = f;
  }, Y = (f) => {
    var h;
    (h = e.d3Zoom) == null || h.scaleExtent([e.minZoom, f]), e.maxZoom = f;
  }, q = (f) => {
    var h;
    (h = e.d3Zoom) == null || h.translateExtent(f), e.translateExtent = f;
  }, J = (f) => {
    e.nodeExtent = f, i();
  }, Z = (f) => {
    var h;
    (h = e.d3Zoom) == null || h.clickDistance(f);
  }, se = (f) => {
    e.nodesDraggable = f, e.nodesConnectable = f, e.elementsSelectable = f;
  }, ee = (f) => {
    const h = f instanceof Function ? f(e.nodes) : f;
    !e.initialized && !h.length || (e.nodes = Pa(h, u, e.hooks.error.trigger));
  }, j = (f) => {
    const h = f instanceof Function ? f(e.edges) : f;
    if (!e.initialized && !h.length)
      return;
    const g = Zr(
      h,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    );
    jr(e.connectionLookup, n.value, g), e.edges = g;
  }, A = (f) => {
    const h = f instanceof Function ? f([...e.nodes, ...e.edges]) : f;
    !e.initialized && !h.length || (ee(h.filter(An)), j(h.filter(wn)));
  }, ae = (f) => {
    let h = f instanceof Function ? f(e.nodes) : f;
    h = Array.isArray(h) ? h : [h];
    const g = Pa(h, u, e.hooks.error.trigger), w = [];
    for (const b of g)
      w.push(Sa(b));
    w.length && e.hooks.nodesChange.trigger(w);
  }, M = (f) => {
    let h = f instanceof Function ? f(e.edges) : f;
    h = Array.isArray(h) ? h : [h];
    const g = Zr(
      h,
      e.isValidConnection,
      u,
      c,
      e.hooks.error.trigger,
      e.defaultEdgeOptions,
      e.nodes,
      e.edges
    ), w = [];
    for (const b of g)
      w.push(Sa(b));
    w.length && e.hooks.edgesChange.trigger(w);
  }, G = (f, h = !0, g = !1) => {
    const w = f instanceof Function ? f(e.nodes) : f, b = Array.isArray(w) ? w : [w], V = [], B = [];
    function D(F) {
      const X = l(F);
      for (const K of X)
        (!Qe(K.deletable) || K.deletable) && B.push(Ca(K.id, K.source, K.target, K.sourceHandle, K.targetHandle));
    }
    function U(F) {
      const X = [];
      for (const K of e.nodes)
        K.parentNode === F && X.push(K);
      if (X.length) {
        for (const K of X)
          V.push(Ea(K.id));
        h && D(X);
        for (const K of X)
          U(K.id);
      }
    }
    for (const F of b) {
      const X = typeof F == "string" ? u(F) : F;
      X && (Qe(X.deletable) && !X.deletable || (V.push(Ea(X.id)), h && D([X]), g && U(X.id)));
    }
    B.length && e.hooks.edgesChange.trigger(B), V.length && e.hooks.nodesChange.trigger(V);
  }, O = (f) => {
    const h = f instanceof Function ? f(e.edges) : f, g = Array.isArray(h) ? h : [h], w = [];
    for (const b of g) {
      const V = typeof b == "string" ? c(b) : b;
      V && (Qe(V.deletable) && !V.deletable || w.push(
        Ca(
          typeof b == "string" ? b : b.id,
          V.source,
          V.target,
          V.sourceHandle,
          V.targetHandle
        )
      ));
    }
    e.hooks.edgesChange.trigger(w);
  }, H = (f, h, g = !0) => {
    const w = c(f.id);
    if (!w)
      return !1;
    const b = e.edges.indexOf(w), V = Dy(f, h, w, g, e.hooks.error.trigger);
    if (V) {
      const [B] = Zr(
        [V],
        e.isValidConnection,
        u,
        c,
        e.hooks.error.trigger,
        e.defaultEdgeOptions,
        e.nodes,
        e.edges
      );
      return e.edges = e.edges.map((D, U) => U === b ? B : D), jr(e.connectionLookup, n.value, [B]), B;
    }
    return !1;
  }, L = (f, h, g = { replace: !1 }) => {
    const w = c(f);
    if (!w)
      return;
    const b = typeof h == "function" ? h(w) : h;
    w.data = g.replace ? b : { ...w.data, ...b };
  }, Q = (f) => xa(f, e.nodes), ne = (f) => {
    const h = xa(f, e.edges);
    return jr(e.connectionLookup, n.value, h), h;
  }, le = (f, h, g = { replace: !1 }) => {
    const w = u(f);
    if (!w)
      return;
    const b = typeof h == "function" ? h(w) : h;
    g.replace ? e.nodes.splice(e.nodes.indexOf(w), 1, b) : Object.assign(w, b);
  }, fe = (f, h, g = { replace: !1 }) => {
    const w = u(f);
    if (!w)
      return;
    const b = typeof h == "function" ? h(w) : h;
    w.data = g.replace ? b : { ...w.data, ...b };
  }, xe = (f, h, g = !1) => {
    g ? e.connectionClickStartHandle = f : e.connectionStartHandle = f, e.connectionEndHandle = null, e.connectionStatus = null, h && (e.connectionPosition = h);
  }, Se = (f, h = null, g = null) => {
    e.connectionStartHandle && (e.connectionPosition = f, e.connectionEndHandle = h, e.connectionStatus = g);
  }, oe = (f, h) => {
    e.connectionPosition = { x: Number.NaN, y: Number.NaN }, e.connectionEndHandle = null, e.connectionStatus = null, h ? e.connectionClickStartHandle = null : e.connectionStartHandle = null;
  }, ie = (f) => {
    const h = uy(f), g = h ? null : wo(f) ? f : u(f.id);
    return !h && !g ? [null, null, h] : [h ? f : Zi(g), g, h];
  }, he = (f, h = !0, g = e.nodes) => {
    const [w, b, V] = ie(f);
    if (!w)
      return [];
    const B = [];
    for (const D of g || e.nodes) {
      if (!V && (D.id === b.id || !D.computedPosition))
        continue;
      const U = Zi(D), F = qi(U, w);
      (h && F > 0 || F >= U.width * U.height || F >= Number(w.width) * Number(w.height)) && B.push(D);
    }
    return B;
  }, Ce = (f, h, g = !0) => {
    const [w] = ie(f);
    if (!w)
      return !1;
    const b = qi(w, h);
    return g && b > 0 || b >= Number(w.width) * Number(w.height);
  }, ke = (f) => {
    const { viewport: h, dimensions: g, d3Zoom: w, d3Selection: b, translateExtent: V } = e;
    if (!w || !b || !f.x && !f.y)
      return !1;
    const B = so.translate(h.x + f.x, h.y + f.y).scale(h.zoom), D = [
      [0, 0],
      [g.width, g.height]
    ], U = w.constrain()(B, D, V), F = e.viewport.x !== U.x || e.viewport.y !== U.y || e.viewport.zoom !== U.k;
    return w.transform(b, U), F;
  }, we = (f) => {
    const h = f instanceof Function ? f(e) : f, g = [
      "d3Zoom",
      "d3Selection",
      "d3ZoomHandler",
      "viewportRef",
      "vueFlowRef",
      "dimensions",
      "hooks"
    ];
    Qe(h.defaultEdgeOptions) && (e.defaultEdgeOptions = h.defaultEdgeOptions);
    const w = h.modelValue || h.nodes || h.edges ? [] : void 0;
    w && (h.modelValue && w.push(...h.modelValue), h.nodes && w.push(...h.nodes), h.edges && w.push(...h.edges), A(w));
    const b = () => {
      Qe(h.maxZoom) && Y(h.maxZoom), Qe(h.minZoom) && k(h.minZoom), Qe(h.translateExtent) && q(h.translateExtent);
    };
    for (const V of Object.keys(h)) {
      const B = V, D = h[B];
      ![...qy, ...g].includes(B) && Qe(D) && (e[B] = D);
    }
    cs(() => e.d3Zoom).not.toBeNull().then(b), e.initialized || (e.initialized = !0);
  };
  return {
    updateNodePositions: d,
    updateNodeDimensions: v,
    setElements: A,
    setNodes: ee,
    setEdges: j,
    addNodes: ae,
    addEdges: M,
    removeNodes: G,
    removeEdges: O,
    findNode: u,
    findEdge: c,
    updateEdge: H,
    updateEdgeData: L,
    updateNode: le,
    updateNodeData: fe,
    applyEdgeChanges: ne,
    applyNodeChanges: Q,
    addSelectedElements: I,
    addSelectedNodes: T,
    addSelectedEdges: N,
    setMinZoom: k,
    setMaxZoom: Y,
    setTranslateExtent: q,
    setNodeExtent: J,
    setPaneClickDistance: Z,
    removeSelectedElements: E,
    removeSelectedNodes: P,
    removeSelectedEdges: z,
    startConnection: xe,
    updateConnection: Se,
    endConnection: oe,
    setInteractive: se,
    setState: we,
    getIntersectingNodes: he,
    getIncomers: r,
    getOutgoers: s,
    getConnectedEdges: l,
    getHandleConnections: a,
    isNodeIntersecting: Ce,
    panBy: ke,
    fitView: (f) => o.value.fitView(f),
    zoomIn: (f) => o.value.zoomIn(f),
    zoomOut: (f) => o.value.zoomOut(f),
    zoomTo: (f, h) => o.value.zoomTo(f, h),
    setViewport: (f, h) => o.value.setViewport(f, h),
    setTransform: (f, h) => o.value.setTransform(f, h),
    getViewport: () => o.value.getViewport(),
    getTransform: () => o.value.getTransform(),
    setCenter: (f, h, g) => o.value.setCenter(f, h, g),
    fitBounds: (f, h) => o.value.fitBounds(f, h),
    project: (f) => o.value.project(f),
    screenToFlowCoordinate: (f) => o.value.screenToFlowCoordinate(f),
    flowToScreenCoordinate: (f) => o.value.flowToScreenCoordinate(f),
    toObject: () => {
      const f = [], h = [];
      for (const g of e.nodes) {
        const {
          computedPosition: w,
          handleBounds: b,
          selected: V,
          dimensions: B,
          isParent: D,
          resizing: U,
          dragging: F,
          events: X,
          ...K
        } = g;
        f.push(K);
      }
      for (const g of e.edges) {
        const { selected: w, sourceNode: b, targetNode: V, events: B, ...D } = g;
        h.push(D);
      }
      return JSON.parse(
        JSON.stringify({
          nodes: f,
          edges: h,
          position: [e.viewport.x, e.viewport.y],
          zoom: e.viewport.zoom,
          viewport: e.viewport
        })
      );
    },
    fromObject: (f) => new Promise((h) => {
      const { nodes: g, edges: w, position: b, zoom: V, viewport: B } = f;
      g && ee(g), w && j(w);
      const [D, U] = B?.x && B?.y ? [B.x, B.y] : b ?? [null, null];
      if (D && U) {
        const F = B?.zoom || V || e.viewport.zoom;
        return cs(() => o.value.viewportInitialized).toBe(!0).then(() => {
          o.value.setViewport({
            x: D,
            y: U,
            zoom: F
          }).then(() => {
            h(!0);
          });
        });
      } else
        h(!0);
    }),
    updateNodeInternals: i,
    viewportHelper: o,
    $reset: () => {
      const f = rd();
      if (e.edges = [], e.nodes = [], e.d3Zoom && e.d3Selection) {
        const h = so.translate(f.defaultViewport.x ?? 0, f.defaultViewport.y ?? 0).scale(Vn(f.defaultViewport.zoom ?? 1, f.minZoom, f.maxZoom)), g = e.viewportRef.getBoundingClientRect(), w = [
          [0, 0],
          [g.width, g.height]
        ], b = e.d3Zoom.constrain()(h, w, f.translateExtent);
        e.d3Zoom.transform(e.d3Selection, b);
      }
      we(f);
    },
    $destroy: () => {
    }
  };
}
const Qy = ["data-id", "data-handleid", "data-nodeid", "data-handlepos"], e0 = {
  name: "Handle",
  compatConfig: { MODE: 3 }
}, ao = /* @__PURE__ */ Le({
  ...e0,
  props: {
    id: { default: null },
    type: {},
    position: { default: () => ve.Top },
    isValidConnection: { type: Function },
    connectable: { type: [Boolean, Number, String, Function], default: void 0 },
    connectableStart: { type: Boolean, default: !0 },
    connectableEnd: { type: Boolean, default: !0 }
  },
  setup(e, { expose: t }) {
    const n = jf(e, ["position", "connectable", "connectableStart", "connectableEnd", "id"]), o = Be(() => n.type ?? "source"), i = Be(() => n.isValidConnection ?? null), {
      id: r,
      connectionStartHandle: s,
      connectionClickStartHandle: l,
      connectionEndHandle: a,
      vueFlowRef: u,
      nodesConnectable: c,
      noDragClassName: d,
      noPanClassName: v
    } = Fe(), { id: m, node: T, nodeEl: N, connectedEdges: I } = od(), P = me(), z = Be(() => typeof e.connectableStart < "u" ? e.connectableStart : !0), E = Be(() => typeof e.connectableEnd < "u" ? e.connectableEnd : !0), k = Be(
      () => {
        var j, A, ae, M, G, O;
        return ((j = s.value) == null ? void 0 : j.nodeId) === m && ((A = s.value) == null ? void 0 : A.id) === e.id && ((ae = s.value) == null ? void 0 : ae.type) === o.value || ((M = a.value) == null ? void 0 : M.nodeId) === m && ((G = a.value) == null ? void 0 : G.id) === e.id && ((O = a.value) == null ? void 0 : O.type) === o.value;
      }
    ), Y = Be(
      () => {
        var j, A, ae;
        return ((j = l.value) == null ? void 0 : j.nodeId) === m && ((A = l.value) == null ? void 0 : A.id) === e.id && ((ae = l.value) == null ? void 0 : ae.type) === o.value;
      }
    ), { handlePointerDown: q, handleClick: J } = nd({
      nodeId: m,
      handleId: e.id,
      isValidConnection: i,
      type: o
    }), Z = _e(() => typeof e.connectable == "string" && e.connectable === "single" ? !I.value.some((j) => {
      const A = j[`${o.value}Handle`];
      return j[o.value] !== m ? !1 : A ? A === e.id : !0;
    }) : typeof e.connectable == "number" ? I.value.filter((j) => {
      const A = j[`${o.value}Handle`];
      return j[o.value] !== m ? !1 : A ? A === e.id : !0;
    }).length < e.connectable : typeof e.connectable == "function" ? e.connectable(T, I.value) : Qe(e.connectable) ? e.connectable : c.value);
    Yt(() => {
      var j;
      if (!T.dimensions.width || !T.dimensions.height)
        return;
      const A = (j = T.handleBounds[o.value]) == null ? void 0 : j.find((Q) => Q.id === e.id);
      if (!u.value || A)
        return;
      const ae = u.value.querySelector(".vue-flow__transformationpane");
      if (!N.value || !P.value || !ae || !e.id)
        return;
      const M = N.value.getBoundingClientRect(), G = P.value.getBoundingClientRect(), O = window.getComputedStyle(ae), { m22: H } = new window.DOMMatrixReadOnly(O.transform), L = {
        id: e.id,
        position: e.position,
        x: (G.left - M.left) / H,
        y: (G.top - M.top) / H,
        type: o.value,
        nodeId: m,
        ...mr(P.value)
      };
      T.handleBounds[o.value] = [...T.handleBounds[o.value] ?? [], L];
    });
    function se(j) {
      const A = Js(j);
      Z.value && z.value && (A && j.button === 0 || !A) && q(j);
    }
    function ee(j) {
      !m || !l.value && !z.value || Z.value && J(j);
    }
    return t({
      handleClick: J,
      handlePointerDown: q,
      onClick: ee,
      onPointerDown: se
    }), (j, A) => ($(), R("div", {
      ref_key: "handle",
      ref: P,
      "data-id": `${ue(r)}-${ue(m)}-${e.id}-${o.value}`,
      "data-handleid": e.id,
      "data-nodeid": ue(m),
      "data-handlepos": j.position,
      class: Ze(["vue-flow__handle", [
        `vue-flow__handle-${j.position}`,
        `vue-flow__handle-${e.id}`,
        ue(d),
        ue(v),
        o.value,
        {
          connectable: Z.value,
          connecting: Y.value,
          connectablestart: z.value,
          connectableend: E.value,
          connectionindicator: Z.value && (z.value && !k.value || E.value && k.value)
        }
      ]]),
      onMousedown: se,
      onTouchstartPassive: se,
      onClick: ee
    }, [
      Ge(j.$slots, "default", { id: j.id })
    ], 42, Qy));
  }
}), wr = function({
  sourcePosition: e = ve.Bottom,
  targetPosition: t = ve.Top,
  label: n,
  connectable: o = !0,
  isValidTargetPos: i,
  isValidSourcePos: r,
  data: s
}) {
  const l = s.label ?? n;
  return [
    Re(ao, { type: "target", position: t, connectable: o, isValidConnection: i }),
    typeof l != "string" && l ? Re(l) : Re(ge, [l]),
    Re(ao, { type: "source", position: e, connectable: o, isValidConnection: r })
  ];
};
wr.props = ["sourcePosition", "targetPosition", "label", "isValidTargetPos", "isValidSourcePos", "connectable", "data"];
wr.inheritAttrs = !1;
wr.compatConfig = { MODE: 3 };
const t0 = wr, br = function({
  targetPosition: e = ve.Top,
  label: t,
  connectable: n = !0,
  isValidTargetPos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    Re(ao, { type: "target", position: e, connectable: n, isValidConnection: o }),
    typeof r != "string" && r ? Re(r) : Re(ge, [r])
  ];
};
br.props = ["targetPosition", "label", "isValidTargetPos", "connectable", "data"];
br.inheritAttrs = !1;
br.compatConfig = { MODE: 3 };
const n0 = br, xr = function({
  sourcePosition: e = ve.Bottom,
  label: t,
  connectable: n = !0,
  isValidSourcePos: o,
  data: i
}) {
  const r = i.label ?? t;
  return [
    typeof r != "string" && r ? Re(r) : Re(ge, [r]),
    Re(ao, { type: "source", position: e, connectable: n, isValidConnection: o })
  ];
};
xr.props = ["sourcePosition", "label", "isValidSourcePos", "connectable", "data"];
xr.inheritAttrs = !1;
xr.compatConfig = { MODE: 3 };
const o0 = xr, i0 = ["transform"], r0 = ["width", "height", "x", "y", "rx", "ry"], s0 = ["y"], l0 = {
  name: "EdgeText",
  compatConfig: { MODE: 3 }
}, a0 = /* @__PURE__ */ Le({
  ...l0,
  props: {
    x: {},
    y: {},
    label: {},
    labelStyle: { default: () => ({}) },
    labelShowBg: { type: Boolean, default: !0 },
    labelBgStyle: { default: () => ({}) },
    labelBgPadding: { default: () => [2, 4] },
    labelBgBorderRadius: { default: 2 }
  },
  setup(e) {
    const t = me({ x: 0, y: 0, width: 0, height: 0 }), n = me(null), o = _e(() => `translate(${e.x - t.value.width / 2} ${e.y - t.value.height / 2})`);
    Yt(i), Ie([() => e.x, () => e.y, n, () => e.label], i);
    function i() {
      if (!n.value)
        return;
      const r = n.value.getBBox();
      (r.width !== t.value.width || r.height !== t.value.height) && (t.value = r);
    }
    return (r, s) => ($(), R("g", {
      transform: o.value,
      class: "vue-flow__edge-textwrapper"
    }, [
      r.labelShowBg ? ($(), R("rect", {
        key: 0,
        class: "vue-flow__edge-textbg",
        width: `${t.value.width + 2 * r.labelBgPadding[0]}px`,
        height: `${t.value.height + 2 * r.labelBgPadding[1]}px`,
        x: -r.labelBgPadding[0],
        y: -r.labelBgPadding[1],
        style: it(r.labelBgStyle),
        rx: r.labelBgBorderRadius,
        ry: r.labelBgBorderRadius
      }, null, 12, r0)) : ce("", !0),
      x("text", Fs(r.$attrs, {
        ref_key: "el",
        ref: n,
        class: "vue-flow__edge-text",
        y: t.value.height / 2,
        dy: "0.3em",
        style: r.labelStyle
      }), [
        Ge(r.$slots, "default", {}, () => [
          typeof r.label != "string" ? ($(), Xe(Yn(r.label), { key: 0 })) : ($(), R(ge, { key: 1 }, [
            Ae(te(r.label), 1)
          ], 64))
        ])
      ], 16, s0)
    ], 8, i0));
  }
}), u0 = ["id", "d", "marker-end", "marker-start"], c0 = ["d", "stroke-width"], d0 = {
  name: "BaseEdge",
  inheritAttrs: !1,
  compatConfig: { MODE: 3 }
}, ei = /* @__PURE__ */ Le({
  ...d0,
  props: {
    id: {},
    labelX: {},
    labelY: {},
    path: {},
    label: {},
    markerStart: {},
    markerEnd: {},
    interactionWidth: { default: 20 },
    labelStyle: {},
    labelShowBg: { type: Boolean },
    labelBgStyle: {},
    labelBgPadding: {},
    labelBgBorderRadius: {}
  },
  setup(e, { expose: t }) {
    const n = me(null), o = me(null), i = me(null), r = Xf();
    return t({
      pathEl: n,
      interactionEl: o,
      labelEl: i
    }), (s, l) => ($(), R(ge, null, [
      x("path", Fs(ue(r), {
        id: s.id,
        ref_key: "pathEl",
        ref: n,
        d: s.path,
        class: "vue-flow__edge-path",
        "marker-end": s.markerEnd,
        "marker-start": s.markerStart
      }), null, 16, u0),
      s.interactionWidth ? ($(), R("path", {
        key: 0,
        ref_key: "interactionEl",
        ref: o,
        fill: "none",
        d: s.path,
        "stroke-width": s.interactionWidth,
        "stroke-opacity": 0,
        class: "vue-flow__edge-interaction"
      }, null, 8, c0)) : ce("", !0),
      s.label && s.labelX && s.labelY ? ($(), Xe(a0, {
        key: 1,
        ref_key: "labelEl",
        ref: i,
        x: s.labelX,
        y: s.labelY,
        label: s.label,
        "label-show-bg": s.labelShowBg,
        "label-bg-style": s.labelBgStyle,
        "label-bg-padding": s.labelBgPadding,
        "label-bg-border-radius": s.labelBgBorderRadius,
        "label-style": s.labelStyle
      }, null, 8, ["x", "y", "label", "label-show-bg", "label-bg-style", "label-bg-padding", "label-bg-border-radius", "label-style"])) : ce("", !0)
    ], 64));
  }
});
function sd({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o
}) {
  const i = Math.abs(n - e) / 2, r = n < e ? n + i : n - i, s = Math.abs(o - t) / 2, l = o < t ? o + s : o - s;
  return [r, l, i, s];
}
function ld({
  sourceX: e,
  sourceY: t,
  targetX: n,
  targetY: o,
  sourceControlX: i,
  sourceControlY: r,
  targetControlX: s,
  targetControlY: l
}) {
  const a = e * 0.125 + i * 0.375 + s * 0.375 + n * 0.125, u = t * 0.125 + r * 0.375 + l * 0.375 + o * 0.125, c = Math.abs(a - e), d = Math.abs(u - t);
  return [a, u, c, d];
}
function wi(e, t) {
  return e >= 0 ? 0.5 * e : t * 25 * Math.sqrt(-e);
}
function Ra({ pos: e, x1: t, y1: n, x2: o, y2: i, c: r }) {
  let s, l;
  switch (e) {
    case ve.Left:
      s = t - wi(t - o, r), l = n;
      break;
    case ve.Right:
      s = t + wi(o - t, r), l = n;
      break;
    case ve.Top:
      s = t, l = n - wi(n - i, r);
      break;
    case ve.Bottom:
      s = t, l = n + wi(i - n, r);
      break;
  }
  return [s, l];
}
function Qs(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = ve.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = ve.Top,
    curvature: l = 0.25
  } = e, [a, u] = Ra({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r,
    c: l
  }), [c, d] = Ra({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n,
    c: l
  }), [v, m, T, N] = ld({
    sourceX: t,
    sourceY: n,
    targetX: i,
    targetY: r,
    sourceControlX: a,
    sourceControlY: u,
    targetControlX: c,
    targetControlY: d
  });
  return [
    `M${t},${n} C${a},${u} ${c},${d} ${i},${r}`,
    v,
    m,
    T,
    N
  ];
}
function Va({ pos: e, x1: t, y1: n, x2: o, y2: i }) {
  let r, s;
  switch (e) {
    case ve.Left:
    case ve.Right:
      r = 0.5 * (t + o), s = n;
      break;
    case ve.Top:
    case ve.Bottom:
      r = t, s = 0.5 * (n + i);
      break;
  }
  return [r, s];
}
function ad(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = ve.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = ve.Top
  } = e, [l, a] = Va({
    pos: o,
    x1: t,
    y1: n,
    x2: i,
    y2: r
  }), [u, c] = Va({
    pos: s,
    x1: i,
    y1: r,
    x2: t,
    y2: n
  }), [d, v, m, T] = ld({
    sourceX: t,
    sourceY: n,
    targetX: i,
    targetY: r,
    sourceControlX: l,
    sourceControlY: a,
    targetControlX: u,
    targetControlY: c
  });
  return [
    `M${t},${n} C${l},${a} ${u},${c} ${i},${r}`,
    d,
    v,
    m,
    T
  ];
}
const Ba = {
  [ve.Left]: { x: -1, y: 0 },
  [ve.Right]: { x: 1, y: 0 },
  [ve.Top]: { x: 0, y: -1 },
  [ve.Bottom]: { x: 0, y: 1 }
};
function f0({
  source: e,
  sourcePosition: t = ve.Bottom,
  target: n
}) {
  return t === ve.Left || t === ve.Right ? e.x < n.x ? { x: 1, y: 0 } : { x: -1, y: 0 } : e.y < n.y ? { x: 0, y: 1 } : { x: 0, y: -1 };
}
function za(e, t) {
  return Math.sqrt((t.x - e.x) ** 2 + (t.y - e.y) ** 2);
}
function h0({
  source: e,
  sourcePosition: t = ve.Bottom,
  target: n,
  targetPosition: o = ve.Top,
  center: i,
  offset: r
}) {
  const s = Ba[t], l = Ba[o], a = { x: e.x + s.x * r, y: e.y + s.y * r }, u = { x: n.x + l.x * r, y: n.y + l.y * r }, c = f0({
    source: a,
    sourcePosition: t,
    target: u
  }), d = c.x !== 0 ? "x" : "y", v = c[d];
  let m, T, N;
  const I = { x: 0, y: 0 }, P = { x: 0, y: 0 }, [z, E, k, Y] = sd({
    sourceX: e.x,
    sourceY: e.y,
    targetX: n.x,
    targetY: n.y
  });
  if (s[d] * l[d] === -1) {
    T = i.x ?? z, N = i.y ?? E;
    const J = [
      { x: T, y: a.y },
      { x: T, y: u.y }
    ], Z = [
      { x: a.x, y: N },
      { x: u.x, y: N }
    ];
    s[d] === v ? m = d === "x" ? J : Z : m = d === "x" ? Z : J;
  } else {
    const J = [{ x: a.x, y: u.y }], Z = [{ x: u.x, y: a.y }];
    if (d === "x" ? m = s.x === v ? Z : J : m = s.y === v ? J : Z, t === o) {
      const ae = Math.abs(e[d] - n[d]);
      if (ae <= r) {
        const M = Math.min(r - 1, r - ae);
        s[d] === v ? I[d] = (a[d] > e[d] ? -1 : 1) * M : P[d] = (u[d] > n[d] ? -1 : 1) * M;
      }
    }
    if (t !== o) {
      const ae = d === "x" ? "y" : "x", M = s[d] === l[ae], G = a[ae] > u[ae], O = a[ae] < u[ae];
      (s[d] === 1 && (!M && G || M && O) || s[d] !== 1 && (!M && O || M && G)) && (m = d === "x" ? J : Z);
    }
    const se = { x: a.x + I.x, y: a.y + I.y }, ee = { x: u.x + P.x, y: u.y + P.y }, j = Math.max(Math.abs(se.x - m[0].x), Math.abs(ee.x - m[0].x)), A = Math.max(Math.abs(se.y - m[0].y), Math.abs(ee.y - m[0].y));
    j >= A ? (T = (se.x + ee.x) / 2, N = m[0].y) : (T = m[0].x, N = (se.y + ee.y) / 2);
  }
  return [[
    e,
    { x: a.x + I.x, y: a.y + I.y },
    ...m,
    { x: u.x + P.x, y: u.y + P.y },
    n
  ], T, N, k, Y];
}
function p0(e, t, n, o) {
  const i = Math.min(za(e, t) / 2, za(t, n) / 2, o), { x: r, y: s } = t;
  if (e.x === r && r === n.x || e.y === s && s === n.y)
    return `L${r} ${s}`;
  if (e.y === s) {
    const u = e.x < n.x ? -1 : 1, c = e.y < n.y ? 1 : -1;
    return `L ${r + i * u},${s}Q ${r},${s} ${r},${s + i * c}`;
  }
  const l = e.x < n.x ? 1 : -1, a = e.y < n.y ? -1 : 1;
  return `L ${r},${s + i * a}Q ${r},${s} ${r + i * l},${s}`;
}
function Wo(e) {
  const {
    sourceX: t,
    sourceY: n,
    sourcePosition: o = ve.Bottom,
    targetX: i,
    targetY: r,
    targetPosition: s = ve.Top,
    borderRadius: l = 5,
    centerX: a,
    centerY: u,
    offset: c = 20
  } = e, [d, v, m, T, N] = h0({
    source: { x: t, y: n },
    sourcePosition: o,
    target: { x: i, y: r },
    targetPosition: s,
    center: { x: a, y: u },
    offset: c
  });
  return [d.reduce((P, z, E) => {
    let k;
    return E > 0 && E < d.length - 1 ? k = p0(d[E - 1], z, d[E + 1], l) : k = `${E === 0 ? "M" : "L"}${z.x} ${z.y}`, P += k, P;
  }, ""), v, m, T, N];
}
function g0(e) {
  const { sourceX: t, sourceY: n, targetX: o, targetY: i } = e, [r, s, l, a] = sd({
    sourceX: t,
    sourceY: n,
    targetX: o,
    targetY: i
  });
  return [`M ${t},${n}L ${o},${i}`, r, s, l, a];
}
const v0 = /* @__PURE__ */ Le({
  name: "StraightEdge",
  props: [
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = g0(e);
      return Re(ei, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), m0 = v0, y0 = /* @__PURE__ */ Le({
  name: "SmoothStepEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "borderRadius",
    "markerEnd",
    "markerStart",
    "interactionWidth",
    "offset"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Wo({
        ...e,
        sourcePosition: e.sourcePosition ?? ve.Bottom,
        targetPosition: e.targetPosition ?? ve.Top
      });
      return Re(ei, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), ud = y0, _0 = /* @__PURE__ */ Le({
  name: "StepEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  setup(e, { attrs: t }) {
    return () => Re(ud, { ...e, ...t, borderRadius: 0 });
  }
}), w0 = _0, b0 = /* @__PURE__ */ Le({
  name: "BezierEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "curvature",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = Qs({
        ...e,
        sourcePosition: e.sourcePosition ?? ve.Bottom,
        targetPosition: e.targetPosition ?? ve.Top
      });
      return Re(ei, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), x0 = b0, S0 = /* @__PURE__ */ Le({
  name: "SimpleBezierEdge",
  props: [
    "sourcePosition",
    "targetPosition",
    "label",
    "labelStyle",
    "labelShowBg",
    "labelBgStyle",
    "labelBgPadding",
    "labelBgBorderRadius",
    "sourceY",
    "sourceX",
    "targetX",
    "targetY",
    "markerEnd",
    "markerStart",
    "interactionWidth"
  ],
  compatConfig: { MODE: 3 },
  setup(e, { attrs: t }) {
    return () => {
      const [n, o, i] = ad({
        ...e,
        sourcePosition: e.sourcePosition ?? ve.Bottom,
        targetPosition: e.targetPosition ?? ve.Top
      });
      return Re(ei, {
        path: n,
        labelX: o,
        labelY: i,
        ...t,
        ...e
      });
    };
  }
}), E0 = S0, C0 = {
  input: o0,
  default: t0,
  output: n0
}, N0 = {
  default: x0,
  straight: m0,
  step: w0,
  smoothstep: ud,
  simplebezier: E0
};
function k0(e, t, n) {
  const o = _e(() => (N) => t.value.get(N)), i = _e(() => (N) => n.value.get(N)), r = _e(() => {
    const N = {
      ...N0,
      ...e.edgeTypes
    }, I = Object.keys(N);
    for (const P of e.edges)
      P.type && !I.includes(P.type) && (N[P.type] = P.type);
    return N;
  }), s = _e(() => {
    const N = {
      ...C0,
      ...e.nodeTypes
    }, I = Object.keys(N);
    for (const P of e.nodes)
      P.type && !I.includes(P.type) && (N[P.type] = P.type);
    return N;
  }), l = _e(() => e.onlyRenderVisibleElements ? Yc(
    e.nodes,
    {
      x: 0,
      y: 0,
      width: e.dimensions.width,
      height: e.dimensions.height
    },
    e.viewport,
    !0
  ) : e.nodes), a = _e(() => {
    if (e.onlyRenderVisibleElements) {
      const N = [];
      for (const I of e.edges) {
        const P = t.value.get(I.source), z = t.value.get(I.target);
        Sy({
          sourcePos: P.computedPosition || { x: 0, y: 0 },
          targetPos: z.computedPosition || { x: 0, y: 0 },
          sourceWidth: P.dimensions.width,
          sourceHeight: P.dimensions.height,
          targetWidth: z.dimensions.width,
          targetHeight: z.dimensions.height,
          width: e.dimensions.width,
          height: e.dimensions.height,
          viewport: e.viewport
        }) && N.push(I);
      }
      return N;
    }
    return e.edges;
  }), u = _e(() => [...l.value, ...a.value]), c = _e(() => {
    const N = [];
    for (const I of e.nodes)
      I.selected && N.push(I);
    return N;
  }), d = _e(() => {
    const N = [];
    for (const I of e.edges)
      I.selected && N.push(I);
    return N;
  }), v = _e(() => [
    ...c.value,
    ...d.value
  ]), m = _e(() => {
    const N = [];
    for (const I of e.nodes)
      I.dimensions.width && I.dimensions.height && I.handleBounds !== void 0 && N.push(I);
    return N;
  }), T = _e(
    () => l.value.length > 0 && m.value.length === l.value.length
  );
  return {
    getNode: o,
    getEdge: i,
    getElements: u,
    getEdgeTypes: r,
    getNodeTypes: s,
    getEdges: a,
    getNodes: l,
    getSelectedElements: v,
    getSelectedNodes: c,
    getSelectedEdges: d,
    getNodesInitialized: m,
    areNodesInitialized: T
  };
}
class Mn {
  constructor() {
    this.currentId = 0, this.flows = /* @__PURE__ */ new Map();
  }
  static getInstance() {
    var t;
    const n = (t = xn()) == null ? void 0 : t.appContext.app, o = n?.config.globalProperties.$vueFlowStorage ?? Mn.instance;
    return Mn.instance = o ?? new Mn(), n && (n.config.globalProperties.$vueFlowStorage = Mn.instance), Mn.instance;
  }
  set(t, n) {
    return this.flows.set(t, n);
  }
  get(t) {
    return this.flows.get(t);
  }
  remove(t) {
    return this.flows.delete(t);
  }
  create(t, n) {
    const o = rd(), i = sr(o), r = {};
    for (const [v, m] of Object.entries(i.hooks)) {
      const T = `on${v.charAt(0).toUpperCase() + v.slice(1)}`;
      r[T] = m.on;
    }
    const s = {};
    for (const [v, m] of Object.entries(i.hooks))
      s[v] = m.trigger;
    const l = _e(() => {
      const v = /* @__PURE__ */ new Map();
      for (const m of i.nodes)
        v.set(m.id, m);
      return v;
    }), a = _e(() => {
      const v = /* @__PURE__ */ new Map();
      for (const m of i.edges)
        v.set(m.id, m);
      return v;
    }), u = k0(i, l, a), c = Jy(i, l, a);
    c.setState({ ...i, ...n });
    const d = {
      ...r,
      ...u,
      ...c,
      ...yp(i),
      nodeLookup: l,
      edgeLookup: a,
      emits: s,
      id: t,
      vueFlowVersion: "1.48.2",
      $destroy: () => {
        this.remove(t);
      }
    };
    return this.set(t, d), d;
  }
  getId() {
    return `vue-flow-${this.currentId++}`;
  }
}
function Fe(e) {
  const t = Mn.getInstance(), n = Ts(), o = typeof e == "object", i = o ? e : { id: e }, r = i.id, s = r ?? n?.vueFlowId;
  let l;
  if (n) {
    const a = Ft(Da, null);
    typeof a < "u" && a !== null && (!s || a.id === s) && (l = a);
  }
  if (l || s && (l = t.get(s)), !l || s && l.id !== s) {
    const a = r ?? t.getId(), u = t.create(a, i);
    l = u, (n ?? eu(!0)).run(() => {
      Ie(
        u.applyDefault,
        (d, v, m) => {
          const T = (I) => {
            u.applyNodeChanges(I);
          }, N = (I) => {
            u.applyEdgeChanges(I);
          };
          d ? (u.onNodesChange(T), u.onEdgesChange(N)) : (u.hooks.value.nodesChange.off(T), u.hooks.value.edgesChange.off(N)), m(() => {
            u.hooks.value.nodesChange.off(T), u.hooks.value.edgesChange.off(N);
          });
        },
        { immediate: !0 }
      ), Bo(() => {
        if (l) {
          const d = t.get(l.id);
          d ? d.$destroy() : Qo(`No store instance found for id ${l.id} in storage.`);
        }
      });
    });
  } else
    o && l.setState(i);
  if (n && (On(Da, l), n.vueFlowId = l.id), o) {
    const a = xn();
    a?.type.name !== "VueFlow" && l.emits.error(new tt(et.USEVUEFLOW_OPTIONS));
  }
  return l;
}
function T0(e) {
  const { emits: t, dimensions: n } = Fe();
  let o;
  Yt(() => {
    const i = () => {
      var r, s;
      if (!e.value || !(((s = (r = e.value).checkVisibility) == null ? void 0 : s.call(r)) ?? !0))
        return;
      const l = mr(e.value);
      (l.width === 0 || l.height === 0) && t.error(new tt(et.MISSING_VIEWPORT_DIMENSIONS)), n.value = { width: l.width || 500, height: l.height || 500 };
    };
    i(), window.addEventListener("resize", i), e.value && (o = new ResizeObserver(() => i()), o.observe(e.value)), ur(() => {
      window.removeEventListener("resize", i), o && e.value && o.unobserve(e.value);
    });
  });
}
const M0 = {
  name: "UserSelection",
  compatConfig: { MODE: 3 }
}, I0 = /* @__PURE__ */ Le({
  ...M0,
  props: {
    userSelectionRect: {}
  },
  setup(e) {
    return (t, n) => ($(), R("div", {
      class: "vue-flow__selection vue-flow__container",
      style: it({
        width: `${t.userSelectionRect.width}px`,
        height: `${t.userSelectionRect.height}px`,
        transform: `translate(${t.userSelectionRect.x}px, ${t.userSelectionRect.y}px)`
      })
    }, null, 4));
  }
}), $0 = ["tabIndex"], P0 = {
  name: "NodesSelection",
  compatConfig: { MODE: 3 }
}, A0 = /* @__PURE__ */ Le({
  ...P0,
  setup(e) {
    const { emits: t, viewport: n, getSelectedNodes: o, noPanClassName: i, disableKeyboardA11y: r, userSelectionActive: s } = Fe(), l = id(), a = me(null), u = td({
      el: a,
      onStart(T) {
        t.selectionDragStart(T), t.nodeDragStart(T);
      },
      onDrag(T) {
        t.selectionDrag(T), t.nodeDrag(T);
      },
      onStop(T) {
        t.selectionDragStop(T), t.nodeDragStop(T);
      }
    });
    Yt(() => {
      var T;
      r.value || (T = a.value) == null || T.focus({ preventScroll: !0 });
    });
    const c = _e(() => Gc(o.value)), d = _e(() => ({
      width: `${c.value.width}px`,
      height: `${c.value.height}px`,
      top: `${c.value.y}px`,
      left: `${c.value.x}px`
    }));
    function v(T) {
      t.selectionContextMenu({ event: T, nodes: o.value });
    }
    function m(T) {
      r.value || eo[T.key] && (T.preventDefault(), l(
        {
          x: eo[T.key].x,
          y: eo[T.key].y
        },
        T.shiftKey
      ));
    }
    return (T, N) => !ue(s) && c.value.width && c.value.height ? ($(), R("div", {
      key: 0,
      class: Ze(["vue-flow__nodesselection vue-flow__container", ue(i)]),
      style: it({ transform: `translate(${ue(n).x}px,${ue(n).y}px) scale(${ue(n).zoom})` })
    }, [
      x("div", {
        ref_key: "el",
        ref: a,
        class: Ze([{ dragging: ue(u) }, "vue-flow__nodesselection-rect"]),
        style: it(d.value),
        tabIndex: ue(r) ? void 0 : -1,
        onContextmenu: v,
        onKeydown: m
      }, null, 46, $0)
    ], 6)) : ce("", !0);
  }
});
function O0(e, t) {
  return {
    x: e.clientX - t.left,
    y: e.clientY - t.top
  };
}
const D0 = {
  name: "Pane",
  compatConfig: { MODE: 3 }
}, R0 = /* @__PURE__ */ Le({
  ...D0,
  props: {
    isSelecting: { type: Boolean },
    selectionKeyPressed: { type: Boolean }
  },
  setup(e) {
    const {
      vueFlowRef: t,
      nodes: n,
      viewport: o,
      emits: i,
      userSelectionActive: r,
      removeSelectedElements: s,
      userSelectionRect: l,
      elementsSelectable: a,
      nodesSelectionActive: u,
      getSelectedEdges: c,
      getSelectedNodes: d,
      removeNodes: v,
      removeEdges: m,
      selectionMode: T,
      deleteKeyCode: N,
      multiSelectionKeyCode: I,
      multiSelectionActive: P,
      edgeLookup: z,
      nodeLookup: E,
      connectionLookup: k,
      defaultEdgeOptions: Y,
      connectionStartHandle: q,
      panOnDrag: J
    } = Fe(), Z = mn(null), se = mn(/* @__PURE__ */ new Set()), ee = mn(/* @__PURE__ */ new Set()), j = mn(null), A = Be(() => a.value && (e.isSelecting || r.value)), ae = Be(() => q.value !== null);
    let M = !1, G = !1;
    const O = $o(N, { actInsideInputWithModifier: !1 }), H = $o(I);
    Ie(O, (oe) => {
      oe && (v(d.value), m(c.value), u.value = !1);
    }), Ie(H, (oe) => {
      P.value = oe;
    });
    function L(oe, ie) {
      return (he) => {
        he.target === ie && oe?.(he);
      };
    }
    function Q(oe) {
      if (M || ae.value) {
        M = !1;
        return;
      }
      i.paneClick(oe), s(), u.value = !1;
    }
    function ne(oe) {
      var ie;
      if (Array.isArray(J.value) && ((ie = J.value) != null && ie.includes(2))) {
        oe.preventDefault();
        return;
      }
      i.paneContextMenu(oe);
    }
    function le(oe) {
      i.paneScroll(oe);
    }
    function fe(oe) {
      var ie, he, Ce;
      if (j.value = ((ie = t.value) == null ? void 0 : ie.getBoundingClientRect()) ?? null, !a.value || !e.isSelecting || oe.button !== 0 || oe.target !== Z.value || !j.value)
        return;
      (Ce = (he = oe.target) == null ? void 0 : he.setPointerCapture) == null || Ce.call(he, oe.pointerId);
      const { x: ke, y: we } = O0(oe, j.value);
      G = !0, M = !1, s(), l.value = {
        width: 0,
        height: 0,
        startX: ke,
        startY: we,
        x: ke,
        y: we
      }, i.selectionStart(oe);
    }
    function xe(oe) {
      var ie;
      if (!j.value || !l.value)
        return;
      M = !0;
      const { x: he, y: Ce } = Ht(oe, j.value), { startX: ke = 0, startY: we = 0 } = l.value, Te = {
        startX: ke,
        startY: we,
        x: he < ke ? he : ke,
        y: Ce < we ? Ce : we,
        width: Math.abs(he - ke),
        height: Math.abs(Ce - we)
      }, y = se.value, S = ee.value;
      se.value = new Set(
        Yc(n.value, Te, o.value, T.value === Zs.Partial, !0).map(
          (h) => h.id
        )
      ), ee.value = /* @__PURE__ */ new Set();
      const f = ((ie = Y.value) == null ? void 0 : ie.selectable) ?? !0;
      for (const h of se.value) {
        const g = k.value.get(h);
        if (g)
          for (const { edgeId: w } of g.values()) {
            const b = z.value.get(w);
            b && (b.selectable ?? f) && ee.value.add(w);
          }
      }
      if (!Oa(y, se.value)) {
        const h = gn(E.value, se.value, !0);
        i.nodesChange(h);
      }
      if (!Oa(S, ee.value)) {
        const h = gn(z.value, ee.value);
        i.edgesChange(h);
      }
      l.value = Te, r.value = !0, u.value = !1;
    }
    function Se(oe) {
      var ie;
      oe.button !== 0 || !G || ((ie = oe.target) == null || ie.releasePointerCapture(oe.pointerId), !r.value && l.value && oe.target === Z.value && Q(oe), r.value = !1, l.value = null, u.value = se.value.size > 0, i.selectionEnd(oe), e.selectionKeyPressed && (M = !1), G = !1);
    }
    return (oe, ie) => ($(), R("div", {
      ref_key: "container",
      ref: Z,
      class: Ze(["vue-flow__pane vue-flow__container", { selection: oe.isSelecting }]),
      onClick: ie[0] || (ie[0] = (he) => A.value ? void 0 : L(Q, Z.value)(he)),
      onContextmenu: ie[1] || (ie[1] = (he) => L(ne, Z.value)(he)),
      onWheelPassive: ie[2] || (ie[2] = (he) => L(le, Z.value)(he)),
      onPointerenter: ie[3] || (ie[3] = (he) => A.value ? void 0 : ue(i).paneMouseEnter(he)),
      onPointerdown: ie[4] || (ie[4] = (he) => A.value ? fe(he) : ue(i).paneMouseMove(he)),
      onPointermove: ie[5] || (ie[5] = (he) => A.value ? xe(he) : ue(i).paneMouseMove(he)),
      onPointerup: ie[6] || (ie[6] = (he) => A.value ? Se(he) : void 0),
      onPointerleave: ie[7] || (ie[7] = (he) => ue(i).paneMouseLeave(he))
    }, [
      Ge(oe.$slots, "default"),
      ue(r) && ue(l) ? ($(), Xe(I0, {
        key: 0,
        "user-selection-rect": ue(l)
      }, null, 8, ["user-selection-rect"])) : ce("", !0),
      ue(u) && ue(d).length ? ($(), Xe(A0, { key: 1 })) : ce("", !0)
    ], 34));
  }
}), V0 = {
  name: "Transform",
  compatConfig: { MODE: 3 }
}, B0 = /* @__PURE__ */ Le({
  ...V0,
  setup(e) {
    const { viewport: t, fitViewOnInit: n, fitViewOnInitDone: o } = Fe(), i = _e(() => n.value ? !o.value : !1), r = _e(() => `translate(${t.value.x}px,${t.value.y}px) scale(${t.value.zoom})`);
    return (s, l) => ($(), R("div", {
      class: "vue-flow__transformationpane vue-flow__container",
      style: it({ transform: r.value, opacity: i.value ? 0 : void 0 })
    }, [
      Ge(s.$slots, "default")
    ], 4));
  }
}), z0 = {
  name: "Viewport",
  compatConfig: { MODE: 3 }
}, H0 = /* @__PURE__ */ Le({
  ...z0,
  setup(e) {
    const {
      minZoom: t,
      maxZoom: n,
      defaultViewport: o,
      translateExtent: i,
      zoomActivationKeyCode: r,
      selectionKeyCode: s,
      panActivationKeyCode: l,
      panOnScroll: a,
      panOnScrollMode: u,
      panOnScrollSpeed: c,
      panOnDrag: d,
      zoomOnDoubleClick: v,
      zoomOnPinch: m,
      zoomOnScroll: T,
      preventScrolling: N,
      noWheelClassName: I,
      noPanClassName: P,
      emits: z,
      connectionStartHandle: E,
      userSelectionActive: k,
      paneDragging: Y,
      d3Zoom: q,
      d3Selection: J,
      d3ZoomHandler: Z,
      viewport: se,
      viewportRef: ee,
      paneClickDistance: j
    } = Fe();
    T0(ee);
    const A = mn(!1), ae = mn(!1);
    let M = null, G = !1, O = 0, H = {
      x: 0,
      y: 0,
      zoom: 0
    };
    const L = $o(l), Q = $o(s), ne = $o(r), le = Be(
      () => (!Q.value || Q.value && s.value === !0) && (L.value || d.value)
    ), fe = Be(() => L.value || a.value), xe = Be(() => s.value === !0 && le.value !== !0), Se = Be(
      () => Q.value && s.value !== !0 || k.value || xe.value
    ), oe = Be(() => E.value !== null);
    Yt(() => {
      if (!ee.value) {
        Qo("Viewport element is missing");
        return;
      }
      const we = ee.value, Te = we.getBoundingClientRect(), y = ny().clickDistance(j.value).scaleExtent([t.value, n.value]).translateExtent(i.value), S = It(we).call(y), f = S.on("wheel.zoom"), h = so.translate(o.value.x ?? 0, o.value.y ?? 0).scale(Vn(o.value.zoom ?? 1, t.value, n.value)), g = [
        [0, 0],
        [Te.width, Te.height]
      ], w = y.constrain()(h, g, i.value);
      y.transform(S, w), y.wheelDelta(wa), q.value = y, J.value = S, Z.value = f, se.value = { x: w.x, y: w.y, zoom: w.k }, y.on("start", (b) => {
        var V;
        if (!b.sourceEvent)
          return null;
        O = b.sourceEvent.button, A.value = !0;
        const B = Ce(b.transform);
        ((V = b.sourceEvent) == null ? void 0 : V.type) === "mousedown" && (Y.value = !0), H = B, z.viewportChangeStart(B), z.moveStart({ event: b, flowTransform: B });
      }), y.on("end", (b) => {
        if (!b.sourceEvent)
          return null;
        if (A.value = !1, Y.value = !1, ie(le.value, O ?? 0) && !G && z.paneContextMenu(b.sourceEvent), G = !1, he(H, b.transform)) {
          const V = Ce(b.transform);
          H = V, z.viewportChangeEnd(V), z.moveEnd({ event: b, flowTransform: V });
        }
      }), y.filter((b) => {
        var V;
        const B = ne.value || T.value, D = m.value && b.ctrlKey, U = b.button, F = b.type === "wheel";
        if (U === 1 && b.type === "mousedown" && (ke(b, "vue-flow__node") || ke(b, "vue-flow__edge")))
          return !0;
        if (!le.value && !B && !fe.value && !v.value && !m.value || k.value || oe.value && !F || !v.value && b.type === "dblclick" || ke(b, I.value) && F || ke(b, P.value) && (!F || fe.value && F && !ne.value) || !m.value && b.ctrlKey && F || !B && !fe.value && !D && F)
          return !1;
        if (!m && b.type === "touchstart" && ((V = b.touches) == null ? void 0 : V.length) > 1)
          return b.preventDefault(), !1;
        if (!le.value && (b.type === "mousedown" || b.type === "touchstart") || xe.value && Array.isArray(d.value) && d.value.includes(0) && U === 0 || Array.isArray(d.value) && !d.value.includes(U) && (b.type === "mousedown" || b.type === "touchstart"))
          return !1;
        const X = Array.isArray(d.value) && d.value.includes(U) || s.value === !0 && Array.isArray(d.value) && !d.value.includes(0) || !U || U <= 1;
        return (!b.ctrlKey || L.value || F) && X;
      }), Ie(
        [k, le],
        () => {
          k.value && !A.value ? y.on("zoom", null) : k.value || y.on("zoom", (b) => {
            se.value = { x: b.transform.x, y: b.transform.y, zoom: b.transform.k };
            const V = Ce(b.transform);
            G = ie(le.value, O ?? 0), z.viewportChange(V), z.move({ event: b, flowTransform: V });
          });
        },
        { immediate: !0 }
      ), Ie(
        [k, fe, u, ne, m, N, I],
        () => {
          fe.value && !ne.value && !k.value ? S.on(
            "wheel.zoom",
            (b) => {
              if (ke(b, I.value))
                return !1;
              const V = ne.value || T.value, B = m.value && b.ctrlKey;
              if (!(!N.value || fe.value || V || B))
                return !1;
              b.preventDefault(), b.stopImmediatePropagation();
              const U = S.property("__zoom").k || 1, F = Ji();
              if (!L.value && b.ctrlKey && m.value && F) {
                const $e = Vt(b), Ye = wa(b), re = U * 2 ** Ye;
                y.scaleTo(S, re, $e, b);
                return;
              }
              const X = b.deltaMode === 1 ? 20 : 1;
              let K = u.value === Io.Vertical ? 0 : b.deltaX * X, pe = u.value === Io.Horizontal ? 0 : b.deltaY * X;
              !F && b.shiftKey && u.value !== Io.Vertical && !K && pe && (K = pe, pe = 0), y.translateBy(
                S,
                -(K / U) * c.value,
                -(pe / U) * c.value
              );
              const Ne = Ce(S.property("__zoom"));
              M && clearTimeout(M), ae.value ? (z.move({ event: b, flowTransform: Ne }), z.viewportChange(Ne), M = setTimeout(() => {
                z.moveEnd({ event: b, flowTransform: Ne }), z.viewportChangeEnd(Ne), ae.value = !1;
              }, 150)) : (ae.value = !0, z.moveStart({ event: b, flowTransform: Ne }), z.viewportChangeStart(Ne));
            },
            { passive: !1 }
          ) : typeof f < "u" && S.on(
            "wheel.zoom",
            function(b, V) {
              const B = !N.value && b.type === "wheel" && !b.ctrlKey, D = ne.value || T.value, U = m.value && b.ctrlKey;
              if (!D && !a.value && !U && b.type === "wheel" || B || ke(b, I.value))
                return null;
              b.preventDefault(), f.call(this, b, V);
            },
            { passive: !1 }
          );
        },
        { immediate: !0 }
      );
    });
    function ie(we, Te) {
      return Te === 2 && Array.isArray(we) && we.includes(2);
    }
    function he(we, Te) {
      return we.x !== Te.x && !Number.isNaN(Te.x) || we.y !== Te.y && !Number.isNaN(Te.y) || we.zoom !== Te.k && !Number.isNaN(Te.k);
    }
    function Ce(we) {
      return {
        x: we.x,
        y: we.y,
        zoom: we.k
      };
    }
    function ke(we, Te) {
      return we.target.closest(`.${Te}`);
    }
    return (we, Te) => ($(), R("div", {
      ref_key: "viewportRef",
      ref: ee,
      class: "vue-flow__viewport vue-flow__container"
    }, [
      Pe(R0, {
        "is-selecting": Se.value,
        "selection-key-pressed": ue(Q),
        class: Ze({
          connecting: oe.value,
          dragging: ue(Y),
          draggable: ue(d) === !0 || Array.isArray(ue(d)) && ue(d).includes(0)
        })
      }, {
        default: wt(() => [
          Pe(B0, null, {
            default: wt(() => [
              Ge(we.$slots, "default")
            ]),
            _: 3
          })
        ]),
        _: 3
      }, 8, ["is-selecting", "selection-key-pressed", "class"])
    ], 512));
  }
}), L0 = ["id"], F0 = ["id"], U0 = ["id"], G0 = {
  name: "A11yDescriptions",
  compatConfig: { MODE: 3 }
}, Y0 = /* @__PURE__ */ Le({
  ...G0,
  setup(e) {
    const { id: t, disableKeyboardA11y: n, ariaLiveMessage: o } = Fe();
    return (i, r) => ($(), R(ge, null, [
      x("div", {
        id: `${ue(Rc)}-${ue(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select a node. " + te(ue(n) ? "" : "You can then use the arrow keys to move the node around.") + " You can then use the arrow keys to move the node around, press delete to remove it and press escape to cancel. ", 9, L0),
      x("div", {
        id: `${ue(Vc)}-${ue(t)}`,
        style: { display: "none" }
      }, " Press enter or space to select an edge. You can then press delete to remove it or press escape to cancel. ", 8, F0),
      ue(n) ? ce("", !0) : ($(), R("div", {
        key: 0,
        id: `${ue(ay)}-${ue(t)}`,
        "aria-live": "assertive",
        "aria-atomic": "true",
        style: { position: "absolute", width: "1px", height: "1px", margin: "-1px", border: "0", padding: "0", overflow: "hidden", clip: "rect(0px, 0px, 0px, 0px)", "clip-path": "inset(100%)" }
      }, te(ue(o)), 9, U0))
    ], 64));
  }
});
function W0() {
  const e = Fe();
  Ie(
    () => e.viewportHelper.value.viewportInitialized,
    (t) => {
      t && setTimeout(() => {
        e.emits.init(e), e.emits.paneReady(e);
      }, 1);
    }
  );
}
function K0(e, t, n) {
  return n === ve.Left ? e - t : n === ve.Right ? e + t : e;
}
function X0(e, t, n) {
  return n === ve.Top ? e - t : n === ve.Bottom ? e + t : e;
}
const el = function({
  radius: e = 10,
  centerX: t = 0,
  centerY: n = 0,
  position: o = ve.Top,
  type: i
}) {
  return Re("circle", {
    class: `vue-flow__edgeupdater vue-flow__edgeupdater-${i}`,
    cx: K0(t, e, o),
    cy: X0(n, e, o),
    r: e,
    stroke: "transparent",
    fill: "transparent"
  });
};
el.props = ["radius", "centerX", "centerY", "position", "type"];
el.compatConfig = { MODE: 3 };
const Ha = el, j0 = /* @__PURE__ */ Le({
  name: "Edge",
  compatConfig: { MODE: 3 },
  props: ["id"],
  setup(e) {
    const {
      id: t,
      addSelectedEdges: n,
      connectionMode: o,
      edgeUpdaterRadius: i,
      emits: r,
      nodesSelectionActive: s,
      noPanClassName: l,
      getEdgeTypes: a,
      removeSelectedEdges: u,
      findEdge: c,
      findNode: d,
      isValidConnection: v,
      multiSelectionActive: m,
      disableKeyboardA11y: T,
      elementsSelectable: N,
      edgesUpdatable: I,
      edgesFocusable: P,
      hooks: z
    } = Fe(), E = _e(() => c(e.id)), { emit: k, on: Y } = zy(E.value, r), q = Ft(_r), J = xn(), Z = me(!1), se = me(!1), ee = me(""), j = me(null), A = me("source"), ae = me(null), M = Be(
      () => typeof E.value.selectable > "u" ? N.value : E.value.selectable
    ), G = Be(() => typeof E.value.updatable > "u" ? I.value : E.value.updatable), O = Be(() => typeof E.value.focusable > "u" ? P.value : E.value.focusable);
    On(Ry, e.id), On(Vy, ae);
    const H = _e(() => E.value.class instanceof Function ? E.value.class(E.value) : E.value.class), L = _e(() => E.value.style instanceof Function ? E.value.style(E.value) : E.value.style), Q = _e(() => {
      const h = E.value.type || "default", g = q?.[`edge-${h}`];
      if (g)
        return g;
      let w = E.value.template ?? a.value[h];
      if (typeof w == "string" && J) {
        const b = Object.keys(J.appContext.components);
        b && b.includes(h) && (w = $u(h, !1));
      }
      return w && typeof w != "string" ? w : (r.error(new tt(et.EDGE_TYPE_MISSING, w)), !1);
    }), { handlePointerDown: ne } = nd({
      nodeId: ee,
      handleId: j,
      type: A,
      isValidConnection: v,
      edgeUpdaterType: A,
      onEdgeUpdate: xe,
      onEdgeUpdateEnd: Se
    });
    return () => {
      const h = d(E.value.source), g = d(E.value.target), w = "pathOptions" in E.value ? E.value.pathOptions : {};
      if (!h && !g)
        return r.error(new tt(et.EDGE_SOURCE_TARGET_MISSING, E.value.id, E.value.source, E.value.target)), null;
      if (!h)
        return r.error(new tt(et.EDGE_SOURCE_MISSING, E.value.id, E.value.source)), null;
      if (!g)
        return r.error(new tt(et.EDGE_TARGET_MISSING, E.value.id, E.value.target)), null;
      if (!E.value || E.value.hidden || h.hidden || g.hidden)
        return null;
      let b;
      o.value === _n.Strict ? b = h.handleBounds.source : b = [...h.handleBounds.source || [], ...h.handleBounds.target || []];
      const V = Ta(b, E.value.sourceHandle);
      let B;
      o.value === _n.Strict ? B = g.handleBounds.target : B = [...g.handleBounds.target || [], ...g.handleBounds.source || []];
      const D = Ta(B, E.value.targetHandle), U = V?.position || ve.Bottom, F = D?.position || ve.Top, { x: X, y: K } = lo(h, V, U), { x: pe, y: Ne } = lo(g, D, F);
      return E.value.sourceX = X, E.value.sourceY = K, E.value.targetX = pe, E.value.targetY = Ne, Re(
        "g",
        {
          ref: ae,
          key: e.id,
          "data-id": e.id,
          class: [
            "vue-flow__edge",
            `vue-flow__edge-${Q.value === !1 ? "default" : E.value.type || "default"}`,
            l.value,
            H.value,
            {
              updating: Z.value,
              selected: E.value.selected,
              animated: E.value.animated,
              inactive: !M.value && !z.value.edgeClick.hasListeners()
            }
          ],
          tabIndex: O.value ? 0 : void 0,
          "aria-label": E.value.ariaLabel === null ? void 0 : E.value.ariaLabel ?? `Edge from ${E.value.source} to ${E.value.target}`,
          "aria-describedby": O.value ? `${Vc}-${t}` : void 0,
          "aria-roledescription": "edge",
          role: O.value ? "group" : "img",
          ...E.value.domAttributes,
          onClick: ie,
          onContextmenu: he,
          onDblclick: Ce,
          onMouseenter: ke,
          onMousemove: we,
          onMouseleave: Te,
          onKeyDown: O.value ? f : void 0
        },
        [
          se.value ? null : Re(Q.value === !1 ? a.value.default : Q.value, {
            id: e.id,
            sourceNode: h,
            targetNode: g,
            source: E.value.source,
            target: E.value.target,
            type: E.value.type,
            updatable: G.value,
            selected: E.value.selected,
            animated: E.value.animated,
            label: E.value.label,
            labelStyle: E.value.labelStyle,
            labelShowBg: E.value.labelShowBg,
            labelBgStyle: E.value.labelBgStyle,
            labelBgPadding: E.value.labelBgPadding,
            labelBgBorderRadius: E.value.labelBgBorderRadius,
            data: E.value.data,
            events: { ...E.value.events, ...Y },
            style: L.value,
            markerStart: `url('#${Yo(E.value.markerStart, t)}')`,
            markerEnd: `url('#${Yo(E.value.markerEnd, t)}')`,
            sourcePosition: U,
            targetPosition: F,
            sourceX: X,
            sourceY: K,
            targetX: pe,
            targetY: Ne,
            sourceHandleId: E.value.sourceHandle,
            targetHandleId: E.value.targetHandle,
            interactionWidth: E.value.interactionWidth,
            ...w
          }),
          [
            G.value === "source" || G.value === !0 ? [
              Re(
                "g",
                {
                  onMousedown: y,
                  onMouseenter: le,
                  onMouseout: fe
                },
                Re(Ha, {
                  position: U,
                  centerX: X,
                  centerY: K,
                  radius: i.value,
                  type: "source",
                  "data-type": "source"
                })
              )
            ] : null,
            G.value === "target" || G.value === !0 ? [
              Re(
                "g",
                {
                  onMousedown: S,
                  onMouseenter: le,
                  onMouseout: fe
                },
                Re(Ha, {
                  position: F,
                  centerX: pe,
                  centerY: Ne,
                  radius: i.value,
                  type: "target",
                  "data-type": "target"
                })
              )
            ] : null
          ]
        ]
      );
    };
    function le() {
      Z.value = !0;
    }
    function fe() {
      Z.value = !1;
    }
    function xe(h, g) {
      k.update({ event: h, edge: E.value, connection: g });
    }
    function Se(h) {
      k.updateEnd({ event: h, edge: E.value }), se.value = !1;
    }
    function oe(h, g) {
      h.button === 0 && (se.value = !0, ee.value = g ? E.value.target : E.value.source, j.value = (g ? E.value.targetHandle : E.value.sourceHandle) ?? null, A.value = g ? "target" : "source", k.updateStart({ event: h, edge: E.value }), ne(h));
    }
    function ie(h) {
      var g;
      const w = { event: h, edge: E.value };
      M.value && (s.value = !1, E.value.selected && m.value ? (u([E.value]), (g = ae.value) == null || g.blur()) : n([E.value])), k.click(w);
    }
    function he(h) {
      k.contextMenu({ event: h, edge: E.value });
    }
    function Ce(h) {
      k.doubleClick({ event: h, edge: E.value });
    }
    function ke(h) {
      k.mouseEnter({ event: h, edge: E.value });
    }
    function we(h) {
      k.mouseMove({ event: h, edge: E.value });
    }
    function Te(h) {
      k.mouseLeave({ event: h, edge: E.value });
    }
    function y(h) {
      oe(h, !0);
    }
    function S(h) {
      oe(h, !1);
    }
    function f(h) {
      var g;
      !T.value && Bc.includes(h.key) && M.value && (h.key === "Escape" ? ((g = ae.value) == null || g.blur(), u([c(e.id)])) : n([c(e.id)]));
    }
  }
}), Z0 = j0, q0 = /* @__PURE__ */ Le({
  name: "ConnectionLine",
  compatConfig: { MODE: 3 },
  setup() {
    var e;
    const {
      id: t,
      connectionMode: n,
      connectionStartHandle: o,
      connectionEndHandle: i,
      connectionPosition: r,
      connectionLineType: s,
      connectionLineStyle: l,
      connectionLineOptions: a,
      connectionStatus: u,
      viewport: c,
      findNode: d
    } = Fe(), v = (e = Ft(_r)) == null ? void 0 : e["connection-line"], m = _e(() => {
      var z;
      return d((z = o.value) == null ? void 0 : z.nodeId);
    }), T = _e(() => {
      var z;
      return d((z = i.value) == null ? void 0 : z.nodeId) ?? null;
    }), N = _e(() => ({
      x: (r.value.x - c.value.x) / c.value.zoom,
      y: (r.value.y - c.value.y) / c.value.zoom
    })), I = _e(
      () => a.value.markerStart ? `url(#${Yo(a.value.markerStart, t)})` : ""
    ), P = _e(
      () => a.value.markerEnd ? `url(#${Yo(a.value.markerEnd, t)})` : ""
    );
    return () => {
      var z, E, k;
      if (!m.value || !o.value)
        return null;
      const Y = o.value.id, q = o.value.type, J = m.value.handleBounds;
      let Z = J?.[q] ?? [];
      if (n.value === _n.Loose) {
        const L = J?.[q === "source" ? "target" : "source"] ?? [];
        Z = [...Z, ...L];
      }
      if (!Z)
        return null;
      const se = (Y ? Z.find((L) => L.id === Y) : Z[0]) ?? null, ee = se?.position ?? ve.Top, { x: j, y: A } = lo(m.value, se, ee);
      let ae = null;
      T.value && (n.value === _n.Strict ? ae = ((z = T.value.handleBounds[q === "source" ? "target" : "source"]) == null ? void 0 : z.find(
        (L) => {
          var Q;
          return L.id === ((Q = i.value) == null ? void 0 : Q.id);
        }
      )) || null : ae = ((E = [...T.value.handleBounds.source ?? [], ...T.value.handleBounds.target ?? []]) == null ? void 0 : E.find(
        (L) => {
          var Q;
          return L.id === ((Q = i.value) == null ? void 0 : Q.id);
        }
      )) || null);
      const M = ((k = i.value) == null ? void 0 : k.position) ?? (ee ? bs[ee] : null);
      if (!ee || !M)
        return null;
      const G = s.value ?? a.value.type ?? Tn.Bezier;
      let O = "";
      const H = {
        sourceX: j,
        sourceY: A,
        sourcePosition: ee,
        targetX: N.value.x,
        targetY: N.value.y,
        targetPosition: M
      };
      return G === Tn.Bezier ? [O] = Qs(H) : G === Tn.Step ? [O] = Wo({
        ...H,
        borderRadius: 0
      }) : G === Tn.SmoothStep ? [O] = Wo(H) : G === Tn.SimpleBezier ? [O] = ad(H) : O = `M${j},${A} ${N.value.x},${N.value.y}`, Re(
        "svg",
        { class: "vue-flow__edges vue-flow__connectionline vue-flow__container" },
        Re(
          "g",
          { class: "vue-flow__connection" },
          v ? Re(v, {
            sourceX: j,
            sourceY: A,
            sourcePosition: ee,
            targetX: N.value.x,
            targetY: N.value.y,
            targetPosition: M,
            sourceNode: m.value,
            sourceHandle: se,
            targetNode: T.value,
            targetHandle: ae,
            markerEnd: P.value,
            markerStart: I.value,
            connectionStatus: u.value
          }) : Re("path", {
            d: O,
            class: [a.value.class, u.value, "vue-flow__connection-path"],
            style: {
              ...l.value,
              ...a.value.style
            },
            "marker-end": P.value,
            "marker-start": I.value
          })
        )
      );
    };
  }
}), J0 = q0, Q0 = ["id", "markerWidth", "markerHeight", "markerUnits", "orient"], e_ = {
  name: "MarkerType",
  compatConfig: { MODE: 3 }
}, t_ = /* @__PURE__ */ Le({
  ...e_,
  props: {
    id: {},
    type: {},
    color: { default: "none" },
    width: { default: 12.5 },
    height: { default: 12.5 },
    markerUnits: { default: "strokeWidth" },
    orient: { default: "auto-start-reverse" },
    strokeWidth: { default: 1 }
  },
  setup(e) {
    return (t, n) => ($(), R("marker", {
      id: t.id,
      class: "vue-flow__arrowhead",
      viewBox: "-10 -10 20 20",
      refX: "0",
      refY: "0",
      markerWidth: `${t.width}`,
      markerHeight: `${t.height}`,
      markerUnits: t.markerUnits,
      orient: t.orient
    }, [
      t.type === ue(_s).ArrowClosed ? ($(), R("polyline", {
        key: 0,
        style: it({
          stroke: t.color,
          fill: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        points: "-5,-4 0,0 -5,4 -5,-4"
      }, null, 4)) : ce("", !0),
      t.type === ue(_s).Arrow ? ($(), R("polyline", {
        key: 1,
        style: it({
          stroke: t.color,
          strokeWidth: t.strokeWidth
        }),
        "stroke-linecap": "round",
        "stroke-linejoin": "round",
        fill: "none",
        points: "-5,-4 0,0 -5,4"
      }, null, 4)) : ce("", !0)
    ], 8, Q0));
  }
}), n_ = {
  class: "vue-flow__marker vue-flow__container",
  "aria-hidden": "true"
}, o_ = {
  name: "MarkerDefinitions",
  compatConfig: { MODE: 3 }
}, i_ = /* @__PURE__ */ Le({
  ...o_,
  setup(e) {
    const { id: t, edges: n, connectionLineOptions: o, defaultMarkerColor: i } = Fe(), r = _e(() => {
      const s = /* @__PURE__ */ new Set(), l = [], a = (u) => {
        if (u) {
          const c = Yo(u, t);
          s.has(c) || (typeof u == "object" ? l.push({ ...u, id: c, color: u.color || i.value }) : l.push({ id: c, color: i.value, type: u }), s.add(c));
        }
      };
      for (const u of [o.value.markerEnd, o.value.markerStart])
        a(u);
      for (const u of n.value)
        for (const c of [u.markerStart, u.markerEnd])
          a(c);
      return l.sort((u, c) => u.id.localeCompare(c.id));
    });
    return (s, l) => ($(), R("svg", n_, [
      x("defs", null, [
        ($(!0), R(ge, null, Ve(r.value, (a) => ($(), Xe(t_, {
          id: a.id,
          key: a.id,
          type: a.type,
          color: a.color,
          width: a.width,
          height: a.height,
          markerUnits: a.markerUnits,
          "stroke-width": a.strokeWidth,
          orient: a.orient
        }, null, 8, ["id", "type", "color", "width", "height", "markerUnits", "stroke-width", "orient"]))), 128))
      ])
    ]));
  }
}), r_ = {
  name: "Edges",
  compatConfig: { MODE: 3 }
}, s_ = /* @__PURE__ */ Le({
  ...r_,
  setup(e) {
    const { findNode: t, getEdges: n, elevateEdgesOnSelect: o } = Fe();
    return (i, r) => ($(), R(ge, null, [
      Pe(i_),
      ($(!0), R(ge, null, Ve(ue(n), (s) => ($(), R("svg", {
        key: s.id,
        class: "vue-flow__edges vue-flow__container",
        style: it({ zIndex: ue(Ey)(s, ue(t), ue(o)) })
      }, [
        Pe(ue(Z0), {
          id: s.id
        }, null, 8, ["id"])
      ], 4))), 128)),
      Pe(ue(J0))
    ], 64));
  }
}), l_ = /* @__PURE__ */ Le({
  name: "Node",
  compatConfig: { MODE: 3 },
  props: ["id", "resizeObserver"],
  setup(e) {
    const {
      id: t,
      noPanClassName: n,
      selectNodesOnDrag: o,
      nodesSelectionActive: i,
      multiSelectionActive: r,
      emits: s,
      removeSelectedNodes: l,
      addSelectedNodes: a,
      updateNodeDimensions: u,
      onUpdateNodeInternals: c,
      getNodeTypes: d,
      nodeExtent: v,
      elevateNodesOnSelect: m,
      disableKeyboardA11y: T,
      ariaLiveMessage: N,
      snapToGrid: I,
      snapGrid: P,
      nodeDragThreshold: z,
      nodesDraggable: E,
      elementsSelectable: k,
      nodesConnectable: Y,
      nodesFocusable: q,
      hooks: J
    } = Fe(), Z = me(null);
    On(ed, Z), On(Qc, e.id);
    const se = Ft(_r), ee = xn(), j = id(), { node: A, parentNode: ae } = od(e.id), { emit: M, on: G } = Uy(A, s), O = Be(() => typeof A.draggable > "u" ? E.value : A.draggable), H = Be(() => typeof A.selectable > "u" ? k.value : A.selectable), L = Be(() => typeof A.connectable > "u" ? Y.value : A.connectable), Q = Be(() => typeof A.focusable > "u" ? q.value : A.focusable), ne = _e(
      () => H.value || O.value || J.value.nodeClick.hasListeners() || J.value.nodeDoubleClick.hasListeners() || J.value.nodeMouseEnter.hasListeners() || J.value.nodeMouseMove.hasListeners() || J.value.nodeMouseLeave.hasListeners()
    ), le = Be(() => !!A.dimensions.width && !!A.dimensions.height), fe = _e(() => {
      const g = A.type || "default", w = se?.[`node-${g}`];
      if (w)
        return w;
      let b = A.template || d.value[g];
      if (typeof b == "string" && ee) {
        const V = Object.keys(ee.appContext.components);
        V && V.includes(g) && (b = $u(g, !1));
      }
      return b && typeof b != "string" ? b : (s.error(new tt(et.NODE_TYPE_MISSING, b)), !1);
    }), xe = td({
      id: e.id,
      el: Z,
      disabled: () => !O.value,
      selectable: H,
      dragHandle: () => A.dragHandle,
      onStart(g) {
        M.dragStart(g);
      },
      onDrag(g) {
        M.drag(g);
      },
      onStop(g) {
        M.dragStop(g);
      },
      onClick(g) {
        f(g);
      }
    }), Se = _e(() => A.class instanceof Function ? A.class(A) : A.class), oe = _e(() => {
      const g = (A.style instanceof Function ? A.style(A) : A.style) || {}, w = A.width instanceof Function ? A.width(A) : A.width, b = A.height instanceof Function ? A.height(A) : A.height;
      return !g.width && w && (g.width = typeof w == "string" ? w : `${w}px`), !g.height && b && (g.height = typeof b == "string" ? b : `${b}px`), g;
    }), ie = Be(() => Number(A.zIndex ?? oe.value.zIndex ?? 0));
    return c((g) => {
      (g.includes(e.id) || !g.length) && Ce();
    }), Yt(() => {
      Ie(
        () => A.hidden,
        (g = !1, w, b) => {
          !g && Z.value && (e.resizeObserver.observe(Z.value), b(() => {
            Z.value && e.resizeObserver.unobserve(Z.value);
          }));
        },
        { immediate: !0, flush: "post" }
      );
    }), Ie([() => A.type, () => A.sourcePosition, () => A.targetPosition], () => {
      mt(() => {
        u([{ id: e.id, nodeElement: Z.value, forceUpdate: !0 }]);
      });
    }), Ie(
      [
        () => A.position.x,
        () => A.position.y,
        () => {
          var g;
          return (g = ae.value) == null ? void 0 : g.computedPosition.x;
        },
        () => {
          var g;
          return (g = ae.value) == null ? void 0 : g.computedPosition.y;
        },
        () => {
          var g;
          return (g = ae.value) == null ? void 0 : g.computedPosition.z;
        },
        ie,
        () => A.selected,
        () => A.dimensions.height,
        () => A.dimensions.width,
        () => {
          var g;
          return (g = ae.value) == null ? void 0 : g.dimensions.height;
        },
        () => {
          var g;
          return (g = ae.value) == null ? void 0 : g.dimensions.width;
        }
      ],
      ([g, w, b, V, B, D]) => {
        const U = {
          x: g,
          y: w,
          z: D + (m.value && A.selected ? 1e3 : 0)
        };
        typeof b < "u" && typeof V < "u" ? A.computedPosition = yy({ x: b, y: V, z: B }, U) : A.computedPosition = U;
      },
      { flush: "post", immediate: !0 }
    ), Ie([() => A.extent, v], ([g, w], [b, V]) => {
      (g !== b || w !== V) && he();
    }), A.extent === "parent" || typeof A.extent == "object" && "range" in A.extent && A.extent.range === "parent" ? cs(() => le).toBe(!0).then(he) : he(), () => A.hidden ? null : Re(
      "div",
      {
        ref: Z,
        "data-id": A.id,
        class: [
          "vue-flow__node",
          `vue-flow__node-${fe.value === !1 ? "default" : A.type || "default"}`,
          {
            [n.value]: O.value,
            dragging: xe?.value,
            draggable: O.value,
            selected: A.selected,
            selectable: H.value,
            parent: A.isParent
          },
          Se.value
        ],
        style: {
          visibility: le.value ? "visible" : "hidden",
          zIndex: A.computedPosition.z ?? ie.value,
          transform: `translate(${A.computedPosition.x}px,${A.computedPosition.y}px)`,
          pointerEvents: ne.value ? "all" : "none",
          ...oe.value
        },
        tabIndex: Q.value ? 0 : void 0,
        role: Q.value ? "group" : void 0,
        "aria-describedby": T.value ? void 0 : `${Rc}-${t}`,
        "aria-label": A.ariaLabel,
        "aria-roledescription": "node",
        ...A.domAttributes,
        onMouseenter: ke,
        onMousemove: we,
        onMouseleave: Te,
        onContextmenu: y,
        onClick: f,
        onDblclick: S,
        onKeydown: h
      },
      [
        Re(fe.value === !1 ? d.value.default : fe.value, {
          id: A.id,
          type: A.type,
          data: A.data,
          events: { ...A.events, ...G },
          selected: A.selected,
          resizing: A.resizing,
          dragging: xe.value,
          connectable: L.value,
          position: A.computedPosition,
          dimensions: A.dimensions,
          isValidTargetPos: A.isValidTargetPos,
          isValidSourcePos: A.isValidSourcePos,
          parent: A.parentNode,
          parentNodeId: A.parentNode,
          zIndex: A.computedPosition.z ?? ie.value,
          targetPosition: A.targetPosition,
          sourcePosition: A.sourcePosition,
          label: A.label,
          dragHandle: A.dragHandle,
          onUpdateNodeInternals: Ce
        })
      ]
    );
    function he() {
      const g = A.computedPosition, { computedPosition: w, position: b } = qs(
        A,
        I.value ? yr(g, P.value) : g,
        s.error,
        v.value,
        ae.value
      );
      (A.computedPosition.x !== w.x || A.computedPosition.y !== w.y) && (A.computedPosition = { ...A.computedPosition, ...w }), (A.position.x !== b.x || A.position.y !== b.y) && (A.position = b);
    }
    function Ce() {
      Z.value && u([{ id: e.id, nodeElement: Z.value, forceUpdate: !0 }]);
    }
    function ke(g) {
      xe?.value || M.mouseEnter({ event: g, node: A });
    }
    function we(g) {
      xe?.value || M.mouseMove({ event: g, node: A });
    }
    function Te(g) {
      xe?.value || M.mouseLeave({ event: g, node: A });
    }
    function y(g) {
      return M.contextMenu({ event: g, node: A });
    }
    function S(g) {
      return M.doubleClick({ event: g, node: A });
    }
    function f(g) {
      H.value && (!o.value || !O.value || z.value > 0) && xs(
        A,
        r.value,
        a,
        l,
        i,
        !1,
        Z.value
      ), M.click({ event: g, node: A });
    }
    function h(g) {
      if (!(ws(g) || T.value))
        if (Bc.includes(g.key) && H.value) {
          const w = g.key === "Escape";
          xs(
            A,
            r.value,
            a,
            l,
            i,
            w,
            Z.value
          );
        } else O.value && A.selected && eo[g.key] && (g.preventDefault(), N.value = `Moved selected node ${g.key.replace("Arrow", "").toLowerCase()}. New position, x: ${~~A.position.x}, y: ${~~A.position.y}`, j(
          {
            x: eo[g.key].x,
            y: eo[g.key].y
          },
          g.shiftKey
        ));
    }
  }
}), a_ = l_, u_ = {
  height: "0",
  width: "0"
}, c_ = {
  name: "EdgeLabelRenderer",
  compatConfig: { MODE: 3 }
}, d_ = /* @__PURE__ */ Le({
  ...c_,
  setup(e) {
    const { viewportRef: t } = Fe(), n = Be(() => {
      var o;
      return (o = t.value) == null ? void 0 : o.getElementsByClassName("vue-flow__edge-labels")[0];
    });
    return (o, i) => ($(), R("svg", null, [
      ($(), R("foreignObject", u_, [
        ($(), Xe(Df, {
          to: n.value,
          disabled: !n.value
        }, [
          Ge(o.$slots, "default")
        ], 8, ["to", "disabled"]))
      ]))
    ]));
  }
});
function f_(e = { includeHiddenNodes: !1 }) {
  const { nodes: t } = Fe();
  return _e(() => {
    if (t.value.length === 0)
      return !1;
    for (const n of t.value)
      if ((e.includeHiddenNodes || !n.hidden) && (n?.handleBounds === void 0 || n.dimensions.width === 0 || n.dimensions.height === 0))
        return !1;
    return !0;
  });
}
const h_ = { class: "vue-flow__nodes vue-flow__container" }, p_ = {
  name: "Nodes",
  compatConfig: { MODE: 3 }
}, g_ = /* @__PURE__ */ Le({
  ...p_,
  setup(e) {
    const { getNodes: t, updateNodeDimensions: n, emits: o } = Fe(), i = f_(), r = me();
    return Ie(
      i,
      (s) => {
        s && mt(() => {
          o.nodesInitialized(t.value);
        });
      },
      { immediate: !0 }
    ), Yt(() => {
      r.value = new ResizeObserver((s) => {
        const l = s.map((a) => ({
          id: a.target.getAttribute("data-id"),
          nodeElement: a.target,
          forceUpdate: !0
        }));
        mt(() => n(l));
      });
    }), ur(() => {
      var s;
      return (s = r.value) == null ? void 0 : s.disconnect();
    }), (s, l) => ($(), R("div", h_, [
      r.value ? ($(!0), R(ge, { key: 0 }, Ve(ue(t), (a, u, c, d) => {
        const v = [a.id];
        if (d && d.key === a.id && Oh(d, v))
          return d;
        const m = ($(), Xe(ue(a_), {
          id: a.id,
          key: a.id,
          "resize-observer": r.value
        }, null, 8, ["id", "resize-observer"]));
        return m.memo = v, m;
      }, l, 0), 128)) : ce("", !0)
    ]));
  }
});
function v_() {
  const { emits: e } = Fe();
  Yt(() => {
    if (Jc()) {
      const t = document.querySelector(".vue-flow__pane");
      t && window.getComputedStyle(t).zIndex !== "1" && e.error(new tt(et.MISSING_STYLES));
    }
  });
}
const m_ = /* @__PURE__ */ x("div", { class: "vue-flow__edge-labels" }, null, -1), y_ = {
  name: "VueFlow",
  compatConfig: { MODE: 3 }
}, __ = /* @__PURE__ */ Le({
  ...y_,
  props: {
    id: {},
    modelValue: {},
    nodes: {},
    edges: {},
    edgeTypes: {},
    nodeTypes: {},
    connectionMode: {},
    connectionLineType: {},
    connectionLineStyle: { default: void 0 },
    connectionLineOptions: { default: void 0 },
    connectionRadius: {},
    isValidConnection: { type: [Function, null], default: void 0 },
    deleteKeyCode: { default: void 0 },
    selectionKeyCode: { type: [Boolean, null], default: void 0 },
    multiSelectionKeyCode: { default: void 0 },
    zoomActivationKeyCode: { default: void 0 },
    panActivationKeyCode: { default: void 0 },
    snapToGrid: { type: Boolean, default: void 0 },
    snapGrid: {},
    onlyRenderVisibleElements: { type: Boolean, default: void 0 },
    edgesUpdatable: { type: [Boolean, String], default: void 0 },
    nodesDraggable: { type: Boolean, default: void 0 },
    nodesConnectable: { type: Boolean, default: void 0 },
    nodeDragThreshold: {},
    elementsSelectable: { type: Boolean, default: void 0 },
    selectNodesOnDrag: { type: Boolean, default: void 0 },
    panOnDrag: { type: [Boolean, Array], default: void 0 },
    minZoom: {},
    maxZoom: {},
    defaultViewport: {},
    translateExtent: {},
    nodeExtent: {},
    defaultMarkerColor: {},
    zoomOnScroll: { type: Boolean, default: void 0 },
    zoomOnPinch: { type: Boolean, default: void 0 },
    panOnScroll: { type: Boolean, default: void 0 },
    panOnScrollSpeed: {},
    panOnScrollMode: {},
    paneClickDistance: {},
    zoomOnDoubleClick: { type: Boolean, default: void 0 },
    preventScrolling: { type: Boolean, default: void 0 },
    selectionMode: {},
    edgeUpdaterRadius: {},
    fitViewOnInit: { type: Boolean, default: void 0 },
    connectOnClick: { type: Boolean, default: void 0 },
    applyDefault: { type: Boolean, default: void 0 },
    autoConnect: { type: [Boolean, Function], default: void 0 },
    noDragClassName: {},
    noWheelClassName: {},
    noPanClassName: {},
    defaultEdgeOptions: {},
    elevateEdgesOnSelect: { type: Boolean, default: void 0 },
    elevateNodesOnSelect: { type: Boolean, default: void 0 },
    disableKeyboardA11y: { type: Boolean, default: void 0 },
    edgesFocusable: { type: Boolean, default: void 0 },
    nodesFocusable: { type: Boolean, default: void 0 },
    autoPanOnConnect: { type: Boolean, default: void 0 },
    autoPanOnNodeDrag: { type: Boolean, default: void 0 },
    autoPanSpeed: {}
  },
  emits: ["nodesChange", "edgesChange", "nodesInitialized", "paneReady", "init", "updateNodeInternals", "error", "connect", "connectStart", "connectEnd", "clickConnectStart", "clickConnectEnd", "moveStart", "move", "moveEnd", "selectionDragStart", "selectionDrag", "selectionDragStop", "selectionContextMenu", "selectionStart", "selectionEnd", "viewportChangeStart", "viewportChange", "viewportChangeEnd", "paneScroll", "paneClick", "paneContextMenu", "paneMouseEnter", "paneMouseMove", "paneMouseLeave", "edgeUpdate", "edgeContextMenu", "edgeMouseEnter", "edgeMouseMove", "edgeMouseLeave", "edgeDoubleClick", "edgeClick", "edgeUpdateStart", "edgeUpdateEnd", "nodeContextMenu", "nodeMouseEnter", "nodeMouseMove", "nodeMouseLeave", "nodeDoubleClick", "nodeClick", "nodeDragStart", "nodeDrag", "nodeDragStop", "miniMapNodeClick", "miniMapNodeDoubleClick", "miniMapNodeMouseEnter", "miniMapNodeMouseMove", "miniMapNodeMouseLeave", "update:modelValue", "update:nodes", "update:edges"],
  setup(e, { expose: t, emit: n }) {
    const o = e, i = Kf(), r = Lr(o, "modelValue", n), s = Lr(o, "nodes", n), l = Lr(o, "edges", n), a = Fe(o), u = Ky({ modelValue: r, nodes: s, edges: l }, o, a);
    return jy(n, a.hooks), W0(), v_(), On(_r, i), Vs(u), t(a), (c, d) => ($(), R("div", {
      ref: ue(a).vueFlowRef,
      class: "vue-flow"
    }, [
      Pe(H0, null, {
        default: wt(() => [
          Pe(s_),
          m_,
          Pe(g_),
          Ge(c.$slots, "zoom-pane")
        ]),
        _: 3
      }),
      Ge(c.$slots, "default"),
      Pe(Y0)
    ], 512));
  }
}), w_ = {
  name: "Panel",
  compatConfig: { MODE: 3 }
}, b_ = /* @__PURE__ */ Le({
  ...w_,
  props: {
    position: {}
  },
  setup(e) {
    const t = e, { userSelectionActive: n } = Fe(), o = _e(() => `${t.position}`.split("-"));
    return (i, r) => ($(), R("div", {
      class: Ze(["vue-flow__panel", o.value]),
      style: it({ pointerEvents: ue(n) ? "none" : "all" })
    }, [
      Ge(i.$slots, "default")
    ], 6));
  }
});
var nn = /* @__PURE__ */ ((e) => (e.Lines = "lines", e.Dots = "dots", e))(nn || {});
const cd = function({ dimensions: e, size: t, color: n }) {
  return Re("path", {
    stroke: n,
    "stroke-width": t,
    d: `M${e[0] / 2} 0 V${e[1]} M0 ${e[1] / 2} H${e[0]}`
  });
}, dd = function({ radius: e, color: t }) {
  return Re("circle", { cx: e, cy: e, r: e, fill: t });
};
nn.Lines + "", nn.Dots + "";
const x_ = {
  [nn.Dots]: "#81818a",
  [nn.Lines]: "#eee"
}, S_ = ["id", "x", "y", "width", "height", "patternTransform"], E_ = {
  key: 2,
  height: "100",
  width: "100"
}, C_ = ["fill"], N_ = ["x", "y", "fill"], k_ = {
  name: "Background",
  compatConfig: { MODE: 3 }
}, T_ = /* @__PURE__ */ Le({
  ...k_,
  props: {
    id: {},
    variant: { default: () => nn.Dots },
    gap: { default: 20 },
    size: { default: 1 },
    lineWidth: { default: 1 },
    patternColor: {},
    color: {},
    bgColor: {},
    height: { default: 100 },
    width: { default: 100 },
    x: { default: 0 },
    y: { default: 0 },
    offset: { default: 0 }
  },
  setup(e) {
    const { id: t, viewport: n } = Fe(), o = _e(() => {
      const s = n.value.zoom, [l, a] = Array.isArray(e.gap) ? e.gap : [e.gap, e.gap], u = [l * s || 1, a * s || 1], c = e.size * s, [d, v] = Array.isArray(e.offset) ? e.offset : [e.offset, e.offset], m = [d * s || 1 + u[0] / 2, v * s || 1 + u[1] / 2];
      return {
        scaledGap: u,
        offset: m,
        size: c
      };
    }), i = Be(() => `pattern-${t}${e.id ? `-${e.id}` : ""}`), r = Be(() => e.color || e.patternColor || x_[e.variant || nn.Dots]);
    return (s, l) => ($(), R("svg", {
      class: "vue-flow__background vue-flow__container",
      style: it({
        height: `${s.height > 100 ? 100 : s.height}%`,
        width: `${s.width > 100 ? 100 : s.width}%`
      })
    }, [
      Ge(s.$slots, "pattern-container", { id: i.value }, () => [
        x("pattern", {
          id: i.value,
          x: ue(n).x % o.value.scaledGap[0],
          y: ue(n).y % o.value.scaledGap[1],
          width: o.value.scaledGap[0],
          height: o.value.scaledGap[1],
          patternTransform: `translate(-${o.value.offset[0]},-${o.value.offset[1]})`,
          patternUnits: "userSpaceOnUse"
        }, [
          Ge(s.$slots, "pattern", {}, () => [
            s.variant === ue(nn).Lines ? ($(), Xe(ue(cd), {
              key: 0,
              size: s.lineWidth,
              color: r.value,
              dimensions: o.value.scaledGap
            }, null, 8, ["size", "color", "dimensions"])) : s.variant === ue(nn).Dots ? ($(), Xe(ue(dd), {
              key: 1,
              color: r.value,
              radius: o.value.size / 2
            }, null, 8, ["color", "radius"])) : ce("", !0),
            s.bgColor ? ($(), R("svg", E_, [
              x("rect", {
                width: "100%",
                height: "100%",
                fill: s.bgColor
              }, null, 8, C_)
            ])) : ce("", !0)
          ])
        ], 8, S_)
      ]),
      x("rect", {
        x: s.x,
        y: s.y,
        width: "100%",
        height: "100%",
        fill: `url(#${i.value})`
      }, null, 8, N_),
      Ge(s.$slots, "default", { id: i.value })
    ], 4));
  }
}), M_ = {
  name: "ControlButton",
  compatConfig: { MODE: 3 }
}, I_ = (e, t) => {
  const n = e.__vccOpts || e;
  for (const [o, i] of t)
    n[o] = i;
  return n;
}, $_ = {
  type: "button",
  class: "vue-flow__controls-button"
};
function P_(e, t, n, o, i, r) {
  return $(), R("button", $_, [
    Ge(e.$slots, "default")
  ]);
}
const bi = /* @__PURE__ */ I_(M_, [["render", P_]]), A_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 32"
}, O_ = /* @__PURE__ */ x("path", { d: "M32 18.133H18.133V32h-4.266V18.133H0v-4.266h13.867V0h4.266v13.867H32z" }, null, -1), D_ = [
  O_
];
function R_(e, t) {
  return $(), R("svg", A_, D_);
}
const V_ = { render: R_ }, B_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 5"
}, z_ = /* @__PURE__ */ x("path", { d: "M0 0h32v4.2H0z" }, null, -1), H_ = [
  z_
];
function L_(e, t) {
  return $(), R("svg", B_, H_);
}
const F_ = { render: L_ }, U_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 32 30"
}, G_ = /* @__PURE__ */ x("path", { d: "M3.692 4.63c0-.53.4-.938.939-.938h5.215V0H4.708C2.13 0 0 2.054 0 4.63v5.216h3.692V4.631zM27.354 0h-5.2v3.692h5.17c.53 0 .984.4.984.939v5.215H32V4.631A4.624 4.624 0 0 0 27.354 0zm.954 24.83c0 .532-.4.94-.939.94h-5.215v3.768h5.215c2.577 0 4.631-2.13 4.631-4.707v-5.139h-3.692v5.139zm-23.677.94a.919.919 0 0 1-.939-.94v-5.138H0v5.139c0 2.577 2.13 4.707 4.708 4.707h5.138V25.77H4.631z" }, null, -1), Y_ = [
  G_
];
function W_(e, t) {
  return $(), R("svg", U_, Y_);
}
const K_ = { render: W_ }, X_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, j_ = /* @__PURE__ */ x("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0 8 0 4.571 3.429 4.571 7.619v3.048H3.048A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047zm4.724-13.866H7.467V7.619c0-2.59 2.133-4.724 4.723-4.724 2.591 0 4.724 2.133 4.724 4.724v3.048z" }, null, -1), Z_ = [
  j_
];
function q_(e, t) {
  return $(), R("svg", X_, Z_);
}
const J_ = { render: q_ }, Q_ = {
  xmlns: "http://www.w3.org/2000/svg",
  viewBox: "0 0 25 32"
}, ew = /* @__PURE__ */ x("path", { d: "M21.333 10.667H19.81V7.619C19.81 3.429 16.38 0 12.19 0c-4.114 1.828-1.37 2.133.305 2.438 1.676.305 4.42 2.59 4.42 5.181v3.048H3.047A3.056 3.056 0 0 0 0 13.714v15.238A3.056 3.056 0 0 0 3.048 32h18.285a3.056 3.056 0 0 0 3.048-3.048V13.714a3.056 3.056 0 0 0-3.048-3.047zM12.19 24.533a3.056 3.056 0 0 1-3.047-3.047 3.056 3.056 0 0 1 3.047-3.048 3.056 3.056 0 0 1 3.048 3.048 3.056 3.056 0 0 1-3.048 3.047z" }, null, -1), tw = [
  ew
];
function nw(e, t) {
  return $(), R("svg", Q_, tw);
}
const ow = { render: nw }, iw = {
  name: "Controls",
  compatConfig: { MODE: 3 }
}, rw = /* @__PURE__ */ Le({
  ...iw,
  props: {
    showZoom: { type: Boolean, default: !0 },
    showFitView: { type: Boolean, default: !0 },
    showInteractive: { type: Boolean, default: !0 },
    fitViewParams: {},
    position: { default: () => Dc.BottomLeft }
  },
  emits: ["zoomIn", "zoomOut", "fitView", "interactionChange"],
  setup(e, { emit: t }) {
    const {
      nodesDraggable: n,
      nodesConnectable: o,
      elementsSelectable: i,
      setInteractive: r,
      zoomIn: s,
      zoomOut: l,
      fitView: a,
      viewport: u,
      minZoom: c,
      maxZoom: d
    } = Fe(), v = Be(() => n.value || o.value || i.value), m = Be(() => u.value.zoom <= c.value), T = Be(() => u.value.zoom >= d.value);
    function N() {
      s(), t("zoomIn");
    }
    function I() {
      l(), t("zoomOut");
    }
    function P() {
      a(e.fitViewParams), t("fitView");
    }
    function z() {
      r(!v.value), t("interactionChange", !v.value);
    }
    return (E, k) => ($(), Xe(ue(b_), {
      class: "vue-flow__controls",
      position: E.position
    }, {
      default: wt(() => [
        Ge(E.$slots, "top"),
        E.showZoom ? ($(), R(ge, { key: 0 }, [
          Ge(E.$slots, "control-zoom-in", {}, () => [
            Pe(bi, {
              class: "vue-flow__controls-zoomin",
              disabled: T.value,
              onClick: N
            }, {
              default: wt(() => [
                Ge(E.$slots, "icon-zoom-in", {}, () => [
                  ($(), Xe(Yn(ue(V_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ]),
          Ge(E.$slots, "control-zoom-out", {}, () => [
            Pe(bi, {
              class: "vue-flow__controls-zoomout",
              disabled: m.value,
              onClick: I
            }, {
              default: wt(() => [
                Ge(E.$slots, "icon-zoom-out", {}, () => [
                  ($(), Xe(Yn(ue(F_))))
                ])
              ]),
              _: 3
            }, 8, ["disabled"])
          ])
        ], 64)) : ce("", !0),
        E.showFitView ? Ge(E.$slots, "control-fit-view", { key: 1 }, () => [
          Pe(bi, {
            class: "vue-flow__controls-fitview",
            onClick: P
          }, {
            default: wt(() => [
              Ge(E.$slots, "icon-fit-view", {}, () => [
                ($(), Xe(Yn(ue(K_))))
              ])
            ]),
            _: 3
          })
        ]) : ce("", !0),
        E.showInteractive ? Ge(E.$slots, "control-interactive", { key: 2 }, () => [
          E.showInteractive ? ($(), Xe(bi, {
            key: 0,
            class: "vue-flow__controls-interactive",
            onClick: z
          }, {
            default: wt(() => [
              v.value ? Ge(E.$slots, "icon-unlock", { key: 0 }, () => [
                ($(), Xe(Yn(ue(ow))))
              ]) : ce("", !0),
              v.value ? ce("", !0) : Ge(E.$slots, "icon-lock", { key: 1 }, () => [
                ($(), Xe(Yn(ue(J_))))
              ])
            ]),
            _: 3
          })) : ce("", !0)
        ]) : ce("", !0),
        Ge(E.$slots, "default")
      ]),
      _: 3
    }, 8, ["position"]));
  }
}), sw = ["title"], lw = ["src"], aw = {
  key: 2,
  class: "wf-fallback-icon"
}, uw = { class: "node-name" }, cw = {
  __name: "CanvasNodeDefault",
  props: ["id", "data", "selected"],
  setup(e) {
    const t = e, n = me(!1), o = _e(() => ({ node: !0, selected: t.selected, success: t.data.state === "COMPLETED", error: t.data.state === "FAILED", running: t.data.state === "RUNNING", waiting: t.data.state?.startsWith("WAITING"), skipped: t.data.state === "SKIPPED", trigger: t.data.component === "core.trigger" }));
    return (i, r) => ($(), R("div", {
      class: Ze(o.value),
      title: e.data.error || e.data.label
    }, [
      e.data.component !== "core.trigger" ? ($(), Xe(ue(ao), {
        key: 0,
        type: "target",
        position: ue(ve).Left
      }, null, 8, ["position"])) : ce("", !0),
      e.data.icon && !n.value ? ($(), R("img", {
        key: 1,
        src: e.data.icon,
        alt: "",
        onError: r[0] || (r[0] = (s) => n.value = !0)
      }, null, 40, lw)) : ($(), R("span", aw, "◇")),
      x("span", uw, te(e.data.label), 1),
      x("small", null, te(e.data.stateLabel || e.data.subtitle), 1),
      ($(!0), R(ge, null, Ve(e.data.outputs, (s, l) => ($(), R(ge, { key: l }, [
        Pe(ue(ao), {
          type: "source",
          id: String(l),
          position: ue(ve).Right,
          style: it({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, null, 8, ["id", "position", "style"]),
        e.data.outputs.length > 1 ? ($(), R("span", {
          key: 0,
          class: "port-label",
          style: it({ top: `${(l + 1) / (e.data.outputs.length + 1) * 100}%` })
        }, te(s), 5)) : ce("", !0)
      ], 64))), 128))
    ], 10, sw));
  }
}, dw = ["id"], fw = /* @__PURE__ */ Le({
  __name: "CanvasArrowHeadMarker",
  props: {
    id: {}
  },
  setup(e) {
    return (t, n) => ($(), R("svg", null, [
      x("defs", null, [
        x("marker", {
          id: e.id,
          viewBox: "-10 -10 20 20",
          refX: "0",
          refY: "0",
          markerWidth: "12.5",
          markerHeight: "12.5",
          markerUnits: "strokeWidth",
          orient: "auto-start-reverse"
        }, [...n[0] || (n[0] = [
          x("polyline", {
            "stroke-linecap": "round",
            "stroke-linejoin": "round",
            points: "-5,-4 0,0 -5,4 -5,-4",
            "stroke-width": "2",
            stroke: "context-stroke",
            fill: "context-stroke"
          }, null, -1)
        ])], 8, dw)
      ])
    ]));
  }
}), La = { Main: "main" }, hw = 130, Fa = 40, Ua = 16, pw = 20, gw = (e, t) => e - pw > t;
function vw(e, {
  connectionType: t = La.Main,
  useBezierPath: n = !1
} = {}) {
  const { targetX: o, targetY: i, sourceX: r, sourceY: s, sourcePosition: l, targetPosition: a } = e, u = s === i;
  if (n || !gw(r, o) || t !== La.Main) {
    const T = Qs(e);
    return {
      segments: [T],
      labelPosition: [T[1], T[2]],
      isConnectorStraight: u
    };
  }
  const c = (r + o) / 2, d = s + hw, v = Wo({
    sourceX: r,
    sourceY: s,
    targetX: c,
    targetY: d,
    sourcePosition: l,
    targetPosition: ve.Right,
    borderRadius: Ua,
    offset: Fa
  }), m = Wo({
    sourceX: c,
    sourceY: d,
    targetX: o,
    targetY: i,
    sourcePosition: ve.Left,
    targetPosition: a,
    borderRadius: Ua,
    offset: Fa
  });
  return {
    segments: [v, m],
    labelPosition: [c, d],
    isConnectorStraight: u
  };
}
const mw = {
  __name: "WorkflowEdge",
  props: [
    "id",
    "sourceX",
    "sourceY",
    "targetX",
    "targetY",
    "sourcePosition",
    "targetPosition",
    "data",
    "selected"
  ],
  setup(e) {
    const t = e, n = _e(() => vw(t));
    return (o, i) => ($(), R(ge, null, [
      ($(!0), R(ge, null, Ve(n.value.segments, (r, s) => ($(), Xe(ue(ei), {
        key: s,
        id: `${e.id}-${s}`,
        path: r[0],
        "marker-end": s === n.value.segments.length - 1 ? "url(#workflow-arrow)" : void 0,
        class: Ze({ traversed: e.data?.traversed, selected: e.selected })
      }, null, 8, ["id", "path", "marker-end", "class"]))), 128)),
      e.data?.label ? ($(), Xe(ue(d_), { key: 0 }, {
        default: wt(() => [
          x("span", {
            class: "edge-label",
            style: it({
              transform: `translate(-50%,-50%) translate(${n.value.labelPosition[0]}px,${n.value.labelPosition[1]}px)`
            })
          }, te(e.data.label), 5)
        ]),
        _: 1
      })) : ce("", !0)
    ], 64));
  }
};
async function yw(e, t) {
  if (!e.ok) {
    const l = await e.json().catch(() => ({}));
    throw new Error(l.detail || `Ошибка запроса (${e.status})`);
  }
  if (!e.headers.get("content-type")?.includes("text/event-stream") || !e.body)
    throw new Error("Сервер не вернул поток ответа");
  const n = e.body.getReader(), o = new TextDecoder();
  let i = "", r;
  function s(l) {
    const a = l.split(/\r?\n/).filter((c) => c.startsWith("data:")).map((c) => c.slice(5).trimStart()).join(`
`);
    if (!a) return;
    const u = JSON.parse(a);
    if (u.type === "error") throw new Error(u.message || "Ошибка LLM");
    u.type === "complete" && (r = u.proposal), t(u);
  }
  try {
    for (; ; ) {
      const { value: l, done: a } = await n.read();
      if (i += o.decode(l, { stream: !a }), i.length > 8 * 1024 * 1024)
        throw new Error("Ответ LLM слишком велик");
      let u;
      for (; u = /\r?\n\r?\n/.exec(i); )
        s(i.slice(0, u.index)), i = i.slice(u.index + u[0].length);
      if (a) break;
    }
    if (i.trim() && s(i), !r)
      throw new Error(
        "Поток прервался до завершения ответа. Повторите сообщение."
      );
    return r;
  } catch (l) {
    throw await n.cancel().catch(() => {
    }), l;
  } finally {
    n.releaseLock();
  }
}
const _w = {
  key: 0,
  class: "wf-error",
  role: "alert"
}, ww = { class: "wf-list-heading" }, bw = { class: "wf-file-actions" }, xw = { class: "wf-list" }, Sw = ["onClick"], Ew = { key: 0 }, Cw = { class: "wf-toolbar" }, Nw = ["disabled"], kw = ["disabled"], Tw = {
  key: 0,
  class: "wf-enabled"
}, Mw = ["disabled"], Iw = ["disabled"], $w = ["value"], Pw = ["disabled"], Aw = ["disabled"], Ow = ["disabled"], Dw = ["disabled"], Rw = ["disabled"], Vw = {
  key: 0,
  class: "wf-update-panel",
  role: "alertdialog",
  "aria-label": "Удаление процесса"
}, Bw = ["disabled"], zw = ["disabled"], Hw = {
  key: 1,
  class: "wf-update-panel",
  open: ""
}, Lw = {
  key: 0,
  class: "wf-hint"
}, Fw = { class: "wf-merge-values" }, Uw = ["onUpdate:modelValue", "disabled", "aria-label"], Gw = ["disabled"], Yw = {
  key: 0,
  class: "wf-hint"
}, Ww = ["disabled"], Kw = {
  key: 2,
  class: "wf-debug-banner"
}, Xw = { key: 0 }, jw = {
  key: 3,
  class: "wf-simulation-cleanup"
}, Zw = ["inert"], qw = {
  key: 0,
  class: "wf-catalog"
}, Jw = ["onClick"], Qw = ["src"], eb = { class: "wf-catalog-title" }, tb = { key: 0 }, nb = { class: "wf-file-actions" }, ob = { class: "wf-canvas" }, ib = { class: "wf-inspector" }, rb = ["src"], sb = {
  key: 0,
  class: "wf-hint"
}, lb = { class: "wf-hint" }, ab = { key: 0 }, ub = { key: 1 }, cb = { key: 2 }, db = { key: 3 }, fb = ["value"], hb = ["value", "onChange"], pb = {
  value: "",
  disabled: ""
}, gb = ["value"], vb = ["value"], mb = ["aria-label", "value", "onChange"], yb = ["value"], _b = ["checked", "onChange"], wb = ["value", "onChange"], bb = ["type", "value", "onChange"], xb = ["value", "onChange"], Sb = {
  key: 5,
  class: "wf-trigger-action"
}, Eb = ["checked"], Cb = ["value"], Nb = ["onUpdate:modelValue"], kb = ["onUpdate:modelValue"], Tb = ["value"], Mb = { key: 0 }, Ib = ["value", "onChange"], $b = { key: 1 }, Pb = ["value", "onChange"], Ab = { key: 2 }, Ob = ["onUpdate:modelValue"], Db = ["onClick"], Rb = ["value"], Vb = ["value"], Bb = ["checked"], zb = ["checked"], Hb = { key: 0 }, Lb = { open: "" }, Fb = { open: "" }, Ub = { open: "" }, Gb = {
  key: 1,
  class: "wf-empty"
}, Yb = ["onClick"], Wb = { key: 0 }, Kb = { key: 0 }, Xb = ["onClick"], jb = {
  key: 0,
  class: "wf-context-entry"
}, Zb = {
  key: 1,
  class: "wf-prompt-panel",
  "aria-label": "Редактирование через LLM"
}, qb = { class: "wf-prompt-heading" }, Jb = ["disabled"], Qb = ["disabled"], e1 = {
  key: 0,
  class: "wf-prompt-hint"
}, t1 = { key: 1 }, n1 = { key: 0 }, o1 = {
  key: 0,
  class: "wf-prompt-status",
  role: "status"
}, i1 = { key: 0 }, r1 = { class: "wf-prompt-compose" }, s1 = ["disabled", "onKeydown"], l1 = ["disabled"], a1 = {
  key: 3,
  class: "wf-modal-backdrop"
}, u1 = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Импорт процесса"
}, c1 = ["onUpdate:modelValue"], d1 = ["value"], f1 = ["onUpdate:modelValue"], h1 = ["value"], p1 = { key: 0 }, g1 = ["disabled"], v1 = {
  key: 4,
  class: "wf-modal-backdrop"
}, m1 = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Проверка шага"
}, y1 = {
  class: "wf-input-picker",
  role: "dialog",
  "aria-modal": "true",
  "aria-label": "Вход симуляции"
}, _1 = ["value"], w1 = { class: "wf-input-search" }, b1 = { key: 0 }, x1 = { class: "wf-input-results" }, S1 = ["onClick"], E1 = { key: 0 }, C1 = ["disabled"], N1 = {
  __name: "Editor",
  setup(e) {
    const t = globalThis.SecretaryI18n?.t || ((C) => C), n = me([]), o = me([]), i = me([]), r = me(null), s = me(null), l = me(null), a = me(""), u = me(""), c = me(!1), d = me(""), v = me(""), m = me(""), T = me([]), N = me(!1), I = me(null), P = me(""), z = me(""), E = me("parameters"), k = me("{}"), Y = me(null), q = me(!1), J = me({}), Z = me(!1), se = me(!1), ee = me(""), j = me(null), A = me(!1), ae = me(!1), M = me([]), G = me(null), O = me(0), H = me(!0), L = me("");
    let Q, ne, le, fe;
    const xe = me(null), Se = me(null), oe = me(null), ie = me({ plugins: {}, bindings: {} }), he = me(!1), Ce = me("{}"), ke = me(""), we = me("{}"), { fitView: Te, setViewport: y, getViewport: S } = Fe();
    let f, h, g, w, b = [], V = [], B = !1, D = Promise.resolve(), U = !1;
    const F = {
      WAITING_EFFECT: "Ожидает проверки внешнего действия",
      WAITING_CHILDREN: "Ожидает дочерние процессы",
      STARTED: "Запуск",
      REVIEW_EDIT: "Контекст отредактирован",
      REVIEW_DECISION: "Решение пользователя",
      TRANSITION: "Переход",
      NATIVE_DECISION: "Решение из карточки",
      ERROR_HANDLED: "Ошибка обработана",
      PENDING: "В очереди",
      BLOCKED: "Ожидает предшественников",
      RUNNING: "Выполняется",
      RETRY: "Повтор",
      WAITING_REVIEW: "Ожидает Review",
      WAITING_TIME: "Ожидает времени",
      WAITING_MAIL: "Ожидает отправки письма",
      OPTIONAL_SKIPPED: "Опциональный компонент пропущен",
      MAIL_QUEUED: "Письмо в очереди",
      MAIL_DISPATCHING: "Отправка письма",
      MAIL_SENT: "Письмо отправлено",
      MAIL_UNKNOWN: "Исход отправки неизвестен",
      MAIL_FAILED: "Ошибка отправки",
      MAIL_SENT_AFTER_CANCEL: "Письмо отправлено после отмены",
      WAITING_PLUGIN: "Ожидает плагин",
      WAITING: "Ожидание",
      COMPLETED: "Завершено",
      SKIPPED: "Пропущено",
      FAILED: "Ошибка",
      CANCELLED: "Отменено",
      REJECTED: "Отклонено"
    }, X = (C) => t(F[C] || C || "");
    async function K(C, p = {}) {
      await globalThis.SecretaryI18n?.ready;
      const _ = await fetch("/api/v1/" + C, {
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        ...p
      });
      let W;
      try {
        W = await _.json();
      } catch {
        W = {};
      }
      if (!_.ok) throw Error(W.detail || `${_.status}`);
      return W;
    }
    async function pe(C) {
      u.value = "";
      try {
        return await C();
      } catch (p) {
        u.value = p.message;
      }
    }
    const Ne = _e(
      () => o.value.filter(
        (C) => !C.hidden && (!z.value || `${C.name} ${C.source_label || ""} ${C.id}`.toLowerCase().includes(z.value.toLowerCase()))
      )
    ), $e = _e(
      () => o.value.filter(
        (C) => C.package_id === "confluence_resources" && C.id.endsWith(":publish_page")
      )
    ), Ye = _e(
      () => Object.fromEntries(o.value.map((C) => [C.id, C]))
    ), re = _e(
      () => s.value?.nodes.find((C) => C.id === a.value)
    ), xt = _e(
      () => Object.entries(
        Ye.value[re.value?.type]?.parameters_schema?.properties || {}
      ).filter(
        ([C]) => re.value?.type !== "core.trigger" || !["action", "object_types"].includes(C)
      )
    );
    function St(C) {
      const p = i.value[Number(C)];
      if (!p) return;
      rt();
      const { package_id: _, capability_id: W, component_id: ye, component_version: We } = p;
      Object.assign(re.value.parameters, {
        package_id: _,
        capability_id: W,
        component_id: ye,
        component_version: We
      }), re.value.parameters.config ||= {}, k.value = Je(re.value.parameters), ht();
    }
    const Sn = [
      ["equals", "Равно"],
      ["not_equals", "Не равно"],
      ["contains", "Содержит"],
      ["not_contains", "Не содержит"],
      ["starts_with", "Начинается с"],
      ["ends_with", "Заканчивается на"],
      ["matches", "Соответствует шаблону (regex)"],
      ["exists", "Задано"],
      ["not_exists", "Не задано"],
      ["greater", "Больше"],
      ["greater_or_equal", "Больше или равно"],
      ["less", "Меньше"],
      ["less_or_equal", "Меньше или равно"],
      ["in", "В списке (JSON)"],
      ["not_in", "Не в списке (JSON)"],
      ["is_me", "Это я"]
    ];
    function dt() {
      k.value = Je(re.value.parameters), ht();
    }
    function ft(C) {
      rt(), C ? re.value.parameters.action = {
        id: "action-" + crypto.randomUUID().slice(0, 8),
        label: re.value.name || "Запустить процесс",
        checks: []
      } : delete re.value.parameters.action, dt();
    }
    function Et() {
      rt();
      const C = re.value.parameters.action;
      C.checks ||= [], C.checks.push({
        path: "title",
        operator: "contains",
        value: "",
        ignore_case: !0
      }), dt();
    }
    function ti(C) {
      rt(), re.value.parameters.action.checks.splice(C, 1), dt();
    }
    function ni(C, p) {
      pe(() => {
        if (rt(), ["in", "not_in"].includes(C.operator) || typeof C.value == "object")
          C.value = JSON.parse(p);
        else if (typeof C.value == "number") {
          const _ = Number(p);
          if (!p.trim() || !Number.isFinite(_)) throw Error("Укажите число");
          C.value = _;
        } else if (typeof C.value == "boolean") {
          if (!["true", "false"].includes(p))
            throw Error("Укажите true или false");
          C.value = p === "true";
        } else C.value = p;
        dt();
      });
    }
    function fd(C, p) {
      rt(), C.value = { string: "", number: 0, boolean: !1, object: [] }[p], dt();
    }
    function Sr(C, p) {
      const _ = re.value.parameters[C];
      return p.type === "string" ? _ || "" : Je(_);
    }
    function Bn(C, p, _) {
      pe(() => {
        rt();
        let W = _;
        p.type === "boolean" ? W = _ : p.type === "number" || p.type === "integer" ? W = Number(_) : p.type !== "string" && (W = JSON.parse(_)), re.value.parameters[C] = W, C === "object_type" && delete re.value.parameters.object_types, k.value = Je(re.value.parameters), ht();
      });
    }
    const Ct = _e(
      () => l.value?.steps.find((C) => C.node_id === a.value)
    ), hd = _e(
      () => Y.value === null ? null : l.value?.history[Y.value]
    ), tl = _e(
      () => s.value?.nodes.filter((C) => C.type === "core.trigger") || []
    );
    function nl(C) {
      if (!C || C.type === "core.finish") return [];
      const p = [...Ye.value[C.type]?.outputs || ["Далее"]];
      return (C.settings?.on_error || C.parameters?.on_error) === "branch" && p.push("Ошибка"), p;
    }
    function Er(C) {
      return s.value?.nodes.find((p) => p.id === C)?.name || C;
    }
    function oi(C, p) {
      l.value || (rt(), (re.value.settings ??= {})[C] = p, ht());
    }
    const pd = _e(
      () => s.value?.nodes.map((C) => {
        const p = l.value?.steps.find((W) => W.node_id === C.id), _ = Ye.value[C.type] || C.component_snapshot || {};
        return {
          id: C.id,
          type: "workflow",
          position: { x: C.position[0], y: C.position[1] },
          data: {
            label: C.name,
            component: C.type,
            icon: _.icon,
            outputs: nl(C),
            state: p?.state,
            stateLabel: X(p?.state),
            error: p?.error,
            subtitle: _.name || C.type
          },
          selected: C.id === a.value,
          draggable: !l.value
        };
      }) || []
    ), gd = _e(() => {
      const C = [];
      for (const [p, _] of Object.entries(s.value?.connections || {}))
        for (const [W, ye] of (_.main || []).entries())
          for (const We of ye) {
            const co = l.value?.history.some(
              (st) => st.kind === "transition" && st.data.from === p && st.data.to === We.node
            );
            C.push({
              id: `${p}:${W}:${We.node}`,
              type: "workflow",
              source: p,
              target: We.node,
              sourceHandle: String(W),
              data: {
                traversed: co,
                label: nl(s.value.nodes.find((st) => st.id === p))[W]
              }
            });
          }
      return C;
    }), Cr = _e(
      () => hd.value?.data || {
        input: Ct.value?.input,
        output: Ct.value?.output,
        changes: l.value?.history.filter((C) => C.step_id === Ct.value?.id).flatMap((C) => C.data.changes || [])
      }
    ), Je = (C) => JSON.stringify(C ?? null, null, 2), zn = (C) => JSON.parse(JSON.stringify(C));
    function ol() {
      const C = document.querySelector('[data-panel="workflows"]');
      C && C.click(), document.body.classList.add("workflow-settings");
    }
    function il() {
      return JSON.stringify({
        definition_id: r.value?.id || null,
        run_id: l.value?.id || null,
        view: {
          debug: !!l.value,
          node: a.value,
          inspector: E.value,
          viewport: S()
        }
      });
    }
    function rl() {
      U && fetch("/api/v1/admin/workflow-session", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        credentials: "same-origin",
        body: il(),
        keepalive: !0
      }).catch(() => {
      });
    }
    function Kt() {
      U && (clearTimeout(w), w = setTimeout(
        () => K("admin/workflow-session", {
          method: "PUT",
          body: il()
        }).catch((C) => u.value = C.message),
        250
      ));
    }
    async function Hn() {
      const [C, p] = await Promise.all([
        K("admin/workflows"),
        K("admin/workflow-components")
      ]);
      n.value = C.items, o.value = p.items, i.value = p.optional_targets || [];
    }
    async function Xt(C, p = null, _ = {}) {
      ri(!0), await pe(async () => {
        r.value = await K(`admin/workflows/${encodeURIComponent(C)}`), J.value = {}, Z.value = !1, l.value = p ? await K(`admin/workflow-runs/${p}`) : null, s.value = zn(l.value?.graph || r.value.draft), a.value = _.node || "", E.value = _.inspector || "parameters", Y.value = null, b = [], V = [], await mt(), _.viewport ? y(_.viewport) : Te({ padding: 0.2 }), Kt();
      });
    }
    function rt() {
      B || l.value || (b.push(JSON.stringify(s.value)), b.length > 50 && b.shift(), V = []);
    }
    function ht() {
      d.value = "", clearTimeout(g), g = setTimeout(() => Nt(!1), 600);
    }
    async function Nt(C = !0) {
      if (!r.value || l.value) return;
      const p = r.value.id, _ = zn(s.value);
      D = D.catch(() => {
      }).then(async () => {
        const W = r.value;
        if (!W || W.id !== p) return;
        const ye = await K(`admin/workflows/${encodeURIComponent(p)}`, {
          method: "PUT",
          body: JSON.stringify({
            name: W.name,
            description: W.description,
            enabled: W.enabled,
            revision: W.draft_revision,
            graph: _
          })
        });
        r.value?.id === p && (r.value.draft_revision = ye.draft_revision, r.value.pending_update = ye.pending_update, d.value = t("Сохранено"));
      });
      try {
        await D;
      } catch (W) {
        if (u.value = W.message, C) throw W;
      }
    }
    Ie(se, async () => {
      await mt(), requestAnimationFrame(
        () => requestAnimationFrame(() => {
          r.value && Te({ padding: 0.2 });
        })
      );
    });
    function ii() {
      Q?.abort(), Q = null, A.value = !1;
      for (const C of M.value)
        C.state === "pending" && (C.state = "cancelled", C.content = "Запрос отменён");
    }
    function sl() {
      ii(), ee.value = "", j.value = null, ne = le = fe = null, M.value = [], H.value = !0, O.value = 0, L.value = "";
    }
    function ri(C = !1) {
      ii(), se.value = !1, C && sl();
    }
    async function si() {
      await mt();
      const C = G.value;
      C && H.value && (C.scrollTop = C.scrollHeight);
    }
    function Nr(C) {
      return C && !l.value && r.value?.id === C.id && r.value.draft_revision === C.revision && JSON.stringify(s.value) === C.graph;
    }
    async function kr() {
      const C = ee.value.trim();
      if (!C || A.value || c.value) return;
      const p = M.value.filter((We) => We.role === "user" || We.state === "complete").map((We) => ({ role: We.role, content: We.content }));
      if (p.length > 40) {
        u.value = "Диалог слишком длинный. Начните новый диалог.";
        return;
      }
      const _ = fe === JSON.stringify(s.value) ? le : null, W = new AbortController();
      Q = W, A.value = !0, j.value = null, ee.value = "", O.value = 0, L.value = "Подключаюсь к модели…", H.value = !0, M.value.push(
        { role: "user", content: C, state: "complete" },
        { role: "assistant", content: "", state: "pending" }
      );
      const ye = M.value.at(-1);
      si(), u.value = "";
      try {
        if (clearTimeout(g), await Nt(), W.signal.aborted) return;
        const We = {
          id: r.value.id,
          revision: r.value.draft_revision,
          graph: JSON.stringify(s.value)
        }, co = await fetch(
          `/api/v1/admin/workflows/${encodeURIComponent(We.id)}/prompt/stream`,
          {
            method: "POST",
            credentials: "same-origin",
            signal: W.signal,
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              prompt: C,
              history: p,
              proposal: _,
              revision: We.revision
            })
          }
        ), st = await yw(co, (fo) => {
          W.signal.aborted || (fo.type === "status" && (L.value = fo.message), fo.type === "progress" && (ye.content = fo.text, O.value = fo.received_chars, L.value = "Формирую предложение…", si()));
        });
        if (W.signal.aborted) return;
        if (!Nr(We))
          throw new Error(
            "Черновик изменился. Отправьте сообщение ещё раз для новой версии."
          );
        ne = We, j.value = st, st.graph && (le = st.graph, fe = We.graph), st.ready ? (L.value = "Сохраняю изменения процесса…", await vd(), ye.content = [
          `Процесс «${r.value.name}» обновлён. Изменения сохранены в черновике.`,
          st.applied_summary
        ].filter(Boolean).join(`

`)) : ye.content = [st.summary, ...st.questions, ...st.issues].filter(Boolean).join(`

`), ye.state = "complete", si();
      } catch (We) {
        W.signal.aborted || (ye.content = We.message, ye.state = "error", si());
      } finally {
        Q === W && (A.value = !1, Q = null);
      }
    }
    async function vd() {
      if (!j.value?.ready || !Nr(ne))
        throw new Error("Черновик изменился. Повторите запрос для новой версии.");
      const C = j.value, p = ne;
      c.value = !0, ae.value = !0;
      try {
        const _ = await K(`admin/workflows/${encodeURIComponent(p.id)}`);
        if (!Nr(p) || _.draft_revision !== p.revision)
          throw new Error("Черновик изменился. Повторите запрос для новой версии.");
        const W = zn(s.value), ye = [...b], We = [...V];
        clearTimeout(g), rt(), s.value = zn(C.graph), a.value = "";
        const co = JSON.stringify(s.value);
        try {
          await Nt();
        } catch (st) {
          throw r.value?.id === p.id && JSON.stringify(s.value) === co && (s.value = W, b = ye, V = We), st;
        }
        le = fe = null, C.applied = !0, await mt(), Te({ padding: 0.2 });
      } finally {
        c.value = !1, ae.value = !1;
      }
    }
    async function md() {
      await pe(async () => {
        clearTimeout(g), await Nt(), J.value = {};
      });
    }
    function yd(C) {
      return {
        "/draft/graph": "Граф черновика целиком",
        "/published/graph": "Опубликованный граф целиком"
      }[C.path] || C.path;
    }
    async function ll() {
      const C = r.value, p = await K(
        `admin/workflows/${encodeURIComponent(C.id)}/preview-update`,
        {
          method: "POST",
          body: JSON.stringify({
            revision: C.draft_revision,
            update_id: C.pending_update.id,
            resolutions: J.value
          })
        }
      );
      return r.value.pending_update = p, p;
    }
    async function _d() {
      await pe(async () => {
        c.value = !0, clearTimeout(g), await Nt(), await ll();
      }), c.value = !1;
    }
    async function wd() {
      await pe(async () => {
        if (c.value = !0, clearTimeout(g), await Nt(), (await ll()).unresolved > 0) {
          u.value = "Выберите версии для всех конфликтов. Если изменились связи между шагами, выберите граф целиком.";
          return;
        }
        const p = r.value;
        await K(`admin/workflows/${encodeURIComponent(p.id)}/resolve-update`, {
          method: "POST",
          body: JSON.stringify({
            revision: p.draft_revision,
            update_id: p.pending_update.id,
            resolutions: J.value
          })
        }), await Xt(p.id);
      }), c.value = !1;
    }
    async function bd() {
      await pe(async () => {
        c.value = !0, clearTimeout(g), await D.catch(() => {
        }), await K(`admin/workflows/${encodeURIComponent(r.value.id)}`, {
          method: "DELETE"
        }), r.value = null, s.value = null, l.value = null, Z.value = !1, Kt(), await Hn();
      }), c.value = !1;
    }
    async function xd() {
      await pe(async () => {
        c.value = !0, await Nt();
        const C = await K(`admin/workflows/${r.value.id}/publish`, {
          method: "POST",
          body: JSON.stringify({ revision: r.value.draft_revision })
        });
        r.value.published_version = C.version, d.value = `${t("Опубликована версия")} ${C.version}`;
      }), c.value = !1;
    }
    async function Sd() {
      await pe(async () => {
        const C = await K("admin/workflows", {
          method: "POST",
          body: JSON.stringify({ name: t("Новый процесс") })
        });
        await Hn(), await Xt(C.id);
      });
    }
    async function Ed() {
      ri(!0), await pe(async () => {
        l.value || await Nt(), r.value = null, s.value = null, l.value = null, Kt(), await Hn();
      });
    }
    function Cd(C) {
      if (l.value) return;
      rt();
      const p = {
        id: crypto.randomUUID(),
        type: C.id,
        typeVersion: C.version || 1,
        name: C.name,
        position: [
          250 + s.value.nodes.length % 4 * 240,
          180 + Math.floor(s.value.nodes.length / 4) * 170
        ],
        parameters: {}
      };
      s.value.nodes.push(p), a.value = p.id, ht();
    }
    function Nd(C) {
      if (l.value) return;
      rt();
      const p = (s.value.connections[C.source] ??= { main: [] }).main, _ = Number(C.sourceHandle || 0);
      for (; p.length <= _; ) p.push([]);
      p[_].some((W) => W.node === C.target) || p[_].push({ node: C.target, type: "main", index: 0 }), ht();
    }
    function kd({ edge: C }) {
      if (!l.value) {
        rt();
        for (const p of Object.values(s.value.connections))
          p.main = p.main.map(
            (_) => _.filter(
              (W) => !(C.source === Object.keys(s.value.connections).find(
                (ye) => s.value.connections[ye] === p
              ) && W.node === C.target && String(p.main.indexOf(_)) === C.sourceHandle)
            )
          );
        ht();
      }
    }
    function al() {
      if (l.value || !re.value) return;
      rt();
      const C = a.value;
      s.value.nodes = s.value.nodes.filter((p) => p.id !== C), delete s.value.connections[C];
      for (const p of Object.values(s.value.connections))
        p.main = p.main.map((_) => _.filter((W) => W.node !== C));
      a.value = "", ht();
    }
    function Td() {
      if (l.value || !re.value) return;
      rt();
      const C = zn(re.value);
      C.id = crypto.randomUUID(), C.name += t(" · копия"), C.position = [C.position[0] + 40, C.position[1] + 120], s.value.nodes.push(C), a.value = C.id, ht();
    }
    function Md({ node: C }) {
      if (l.value) return;
      rt();
      const p = s.value.nodes.find((_) => _.id === C.id);
      p.position = [C.position.x, C.position.y], ht();
    }
    function Id({ node: C }) {
      a.value = C.id, Y.value = null, k.value = Je(re.value?.parameters || {}), Kt();
    }
    function $d() {
      pe(() => {
        const C = JSON.parse(k.value);
        if (!C || Array.isArray(C) || typeof C != "object")
          throw Error(t("Ожидается объект JSON"));
        rt(), re.value.parameters = C, ht();
      });
    }
    async function ul() {
      q.value = !0, await pe(async () => {
        const C = await K(
          `admin/workflow-inputs?${new URLSearchParams({ q: v.value, type: m.value })}`
        );
        T.value = C.items;
      }), q.value = !1;
    }
    Ie([v, m], () => {
      clearTimeout(h), h = setTimeout(ul, 250);
    });
    async function Pd() {
      N.value = !0, I.value = null, P.value = tl.value[0]?.id || "", await ul();
    }
    async function Ad() {
      I.value && (c.value = !0, await pe(async () => {
        l.value || await Nt();
        const C = await K(
          `admin/workflows/${r.value.id}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({
              graph: s.value,
              start_node: P.value,
              object_type: I.value.object_type,
              object_id: I.value.id,
              request_id: crypto.randomUUID()
            })
          }
        );
        N.value = !1, l.value = await K(`admin/workflow-runs/${C.id}`), s.value = zn(l.value.graph), E.value = "history", Kt();
      }), c.value = !1);
    }
    async function li() {
      if (!l.value) return;
      const C = l.value.id;
      try {
        const p = await K(`admin/workflow-runs/${C}`);
        l.value?.id === C && (l.value = p);
      } catch (p) {
        u.value = p.message;
      }
    }
    async function cl(C) {
      await pe(async () => {
        await K(`admin/workflow-runs/${l.value.id}/${C}`, {
          method: "POST",
          body: "{}"
        }), await li();
      });
    }
    async function Od() {
      Ce.value = Je({
        date: null,
        source: { id: "application", kind: "manual" },
        sender: null,
        participants: [],
        title: "Проверка шага",
        original: {},
        context: {}
      }), he.value = !0;
    }
    async function Dd() {
      await pe(async () => {
        await Nt();
        const C = await K(
          `admin/workflows/${r.value.id}/steps/${a.value}/simulate`,
          {
            method: "POST",
            body: JSON.stringify({ input: JSON.parse(Ce.value) })
          }
        );
        he.value = !1, await Xt(r.value.id, C.id, { inspector: "history" });
      });
    }
    async function dl(C) {
      await pe(async () => {
        await K(`admin/workflow-steps/${Ct.value.id}/resolve`, {
          method: "POST",
          body: JSON.stringify({
            resolution: C,
            ...C === "performed" ? { output: JSON.parse(we.value) } : {}
          })
        }), await li();
      });
    }
    async function Rd() {
      await pe(async () => {
        await K(`admin/workflow-runs/${l.value.id}/discard-sandbox`, {
          method: "POST",
          body: JSON.stringify({ include_children: !0 })
        }), await li();
      });
    }
    async function Vd() {
      await pe(async () => {
        const C = r.value.id;
        await Xt(C), Kt();
      });
    }
    function Tr(C) {
      if (l.value) return;
      const p = C === "undo" ? b : V, _ = C === "undo" ? V : b;
      p.length && (_.push(JSON.stringify(s.value)), B = !0, s.value = JSON.parse(p.pop()), B = !1, ht());
    }
    function fl(C) {
      ae.value || !document.getElementById("workflows")?.classList.contains("active") || C.target.closest("input,textarea,select,[contenteditable]") || ((C.metaKey || C.ctrlKey) && C.key.toLowerCase() === "z" ? (C.preventDefault(), Tr(C.shiftKey ? "redo" : "undo")) : (C.key === "Delete" || C.key === "Backspace") && al());
    }
    async function Bd() {
      await pe(async () => {
        await Nt();
        const C = await K(`admin/workflows/${r.value.id}/export`), p = new Blob([Je(C)], { type: "application/json" }), _ = URL.createObjectURL(p), W = document.createElement("a");
        W.href = _, W.download = "workflow.improver.json", W.click(), URL.revokeObjectURL(_);
      });
    }
    async function Mr() {
      await pe(async () => {
        oe.value = await K("admin/workflow-imports/check", {
          method: "POST",
          body: JSON.stringify({
            package: Se.value,
            mapping: ie.value
          })
        }), ie.value = oe.value.mapping;
      });
    }
    async function zd(C) {
      await pe(async () => {
        const p = C.target.files[0];
        if (p) {
          if (p.size > 2 * 1024 * 1024) throw Error(t("Слишком большой файл"));
          Se.value = JSON.parse(await p.text()), ie.value = { plugins: {}, bindings: {} }, oe.value = null, await Mr();
        }
      }), C.target.value = "";
    }
    async function Hd() {
      await pe(async () => {
        c.value = !0;
        const C = await K("admin/workflow-imports", {
          method: "POST",
          body: JSON.stringify({
            package: Se.value,
            mapping: ie.value
          })
        });
        Se.value = null, oe.value = null, await Hn(), await Xt(C.id);
      }), c.value = !1;
    }
    return Ie(E, Kt), Ie(Ct, () => {
      we.value = Je(Ct.value?.input || {});
    }), Ie(a, () => {
      k.value = Je(re.value?.parameters || {}), Kt();
    }), Yt(async () => {
      await pe(async () => {
        await Hn();
        const C = await K("admin/workflow-session");
        U = !0, C.definition_id && C.run_id ? (await Xt(C.definition_id, C.run_id, C.view || {}), (C.run_id || location.hash === "#workflows") && ol()) : location.hash === "#workflows" && ol();
      }), window.addEventListener("pagehide", rl), f = setInterval(li, 1500), document.addEventListener("keydown", fl), document.querySelector('[data-panel="workflows"]')?.addEventListener("click", () => {
        document.body.classList.add("workflow-settings"), r.value || Hn().catch((C) => u.value = C.message);
      });
    }), ur(() => {
      ii(), window.removeEventListener("pagehide", rl), clearInterval(f), clearTimeout(h), clearTimeout(g), clearTimeout(w), document.removeEventListener("keydown", fl);
    }), (C, p) => ($(), R("div", {
      class: Ze(["wf-app", { "wf-editing": r.value }])
    }, [
      x("input", {
        ref_key: "importInput",
        ref: xe,
        class: "wf-file-input",
        type: "file",
        accept: ".json,application/json",
        "aria-label": "Выбрать файл процесса",
        onChange: zd
      }, null, 544),
      u.value ? ($(), R("div", _w, [
        Ae(te(u.value), 1),
        x("button", {
          onClick: p[0] || (p[0] = (_) => u.value = ""),
          "aria-label": "Закрыть"
        }, "×")
      ])) : ce("", !0),
      r.value ? ($(), R(ge, { key: 2 }, [
        x("header", Cw, [
          x("button", {
            onClick: Ed,
            disabled: ae.value
          }, "← Список", 8, Nw),
          je(x("input", {
            "onUpdate:modelValue": p[2] || (p[2] = (_) => r.value.name = _),
            disabled: !!l.value || ae.value,
            "aria-label": "Название процесса",
            onChange: ht
          }, null, 40, kw), [
            [Mt, r.value.name]
          ]),
          l.value ? ce("", !0) : ($(), R("label", Tw, [
            je(x("input", {
              type: "checkbox",
              "onUpdate:modelValue": p[3] || (p[3] = (_) => r.value.enabled = _),
              disabled: r.value.fallback || ae.value,
              onChange: ht
            }, null, 40, Mw), [
              [zr, r.value.enabled]
            ]),
            p[50] || (p[50] = Ae("Включён", -1))
          ])),
          x("small", null, te(d.value), 1),
          r.value.runs?.length ? je(($(), R("select", {
            key: 1,
            "onUpdate:modelValue": p[4] || (p[4] = (_) => ke.value = _),
            "aria-label": "История запусков",
            disabled: ae.value,
            onChange: p[5] || (p[5] = (_) => ke.value && Xt(r.value.id, ke.value, { inspector: "history" }))
          }, [
            p[51] || (p[51] = x("option", { value: "" }, "История запусков", -1)),
            ($(!0), R(ge, null, Ve(r.value.runs, (_) => ($(), R("option", {
              key: _.id,
              value: _.id
            }, te(_.mode === "simulation" ? "Симуляция" : "Рабочий") + " · " + te(X(_.state)) + " · " + te(new Date(_.created_at).toLocaleString()), 9, $w))), 128))
          ], 40, Iw)), [
            [Nn, ke.value]
          ]) : ce("", !0),
          l.value ? ce("", !0) : ($(), R(ge, { key: 2 }, [
            x("button", {
              onClick: p[6] || (p[6] = (_) => Nt()),
              disabled: c.value
            }, "Сохранить", 8, Pw),
            x("button", {
              onClick: p[7] || (p[7] = (_) => se.value ? ri() : se.value = !0),
              disabled: c.value
            }, " Изменить через LLM", 8, Aw),
            x("button", {
              onClick: xd,
              disabled: c.value || A.value
            }, " Опубликовать ", 8, Ow)
          ], 64)),
          x("button", {
            class: "primary",
            onClick: Pd,
            disabled: c.value
          }, te(l.value ? "Новая симуляция" : "Симуляция"), 9, Dw),
          !l.value && !r.value.builtin && !r.value.owner_plugin_id && !r.value.deleted_at ? ($(), R("button", {
            key: 3,
            onClick: p[8] || (p[8] = (_) => Z.value = !0),
            disabled: c.value
          }, " Удалить процесс", 8, Rw)) : ce("", !0),
          l.value ? ($(), R("button", {
            key: 4,
            onClick: Vd
          }, "Выйти из отладки")) : ce("", !0)
        ]),
        Z.value ? ($(), R("div", Vw, [
          x("p", null, " Удалить процесс «" + te(r.value.name) + "»? Новые объекты больше не будут запускать этот процесс. История сохранится. ", 1),
          x("button", {
            onClick: bd,
            disabled: c.value
          }, "Удалить", 8, Bw),
          x("button", {
            onClick: p[9] || (p[9] = (_) => Z.value = !1),
            disabled: c.value
          }, "Отмена", 8, zw)
        ])) : ce("", !0),
        !l.value && r.value.pending_update ? ($(), R("details", Hw, [
          x("summary", null, " Обновление процесса · " + te(r.value.pending_update.version), 1),
          p[56] || (p[56] = x("p", null, " Выберите версию для конфликтующих изменений. Рабочий процесс остаётся прежним до применения слияния; неопубликованные правки сохраняются в черновике. ", -1)),
          ($(!0), R(ge, null, Ve(r.value.pending_update.conflicts, (_) => ($(), R("div", {
            key: _.path,
            class: "wf-merge-conflict"
          }, [
            x("strong", null, te(yd(_)), 1),
            _.reason.startsWith("invalid_graph:") ? ($(), R("p", Lw, " Выбранные изменения нарушают структуру графа. Выберите свою версию графа целиком или граф из обновления. Остальные настройки процесса сохраняются. ")) : ce("", !0),
            x("div", Fw, [
              x("div", null, [
                p[52] || (p[52] = Ae(" Исходная версия ", -1)),
                x("pre", null, te(Je(_.base)), 1)
              ]),
              x("div", null, [
                p[53] || (p[53] = Ae(" Ваши изменения ", -1)),
                x("pre", null, te(Je(_.local)), 1)
              ]),
              x("div", null, [
                p[54] || (p[54] = Ae(" Обновление ", -1)),
                x("pre", null, te(Je(_.incoming)), 1)
              ])
            ]),
            je(x("select", {
              "onUpdate:modelValue": (W) => J.value[_.path] = W,
              disabled: c.value,
              onChange: _d,
              "aria-label": _.path
            }, [...p[55] || (p[55] = [
              x("option", { value: void 0 }, "Выберите версию", -1),
              x("option", { value: "local" }, "Оставить свои изменения", -1),
              x("option", { value: "incoming" }, "Принять обновление", -1)
            ])], 40, Uw), [
              [Nn, J.value[_.path]]
            ])
          ]))), 128)),
          x("button", {
            onClick: md,
            disabled: c.value
          }, " Обновить сравнение ", 8, Gw),
          r.value.pending_update.unresolved ? ($(), R("p", Yw, " Осталось выбрать: " + te(r.value.pending_update.unresolved), 1)) : ce("", !0),
          x("button", {
            onClick: wd,
            disabled: c.value || r.value.pending_update.unresolved > 0
          }, " Применить слияние ", 8, Ww)
        ])) : ce("", !0),
        l.value ? ($(), R("div", Kw, [
          x("strong", null, te(l.value.mode === "simulation" ? "Симуляция" : "Рабочий запуск") + " · " + te(X(l.value.state)), 1),
          l.value.mode === "simulation" ? ($(), R("span", Xw, "Рабочие объекты и очереди отправки изолированы от этого запуска.")) : ce("", !0),
          p[57] || (p[57] = x("a", { href: "/app/#tab=review" }, "Открыть Review ↗", -1)),
          l.value.state === "FAILED" ? ($(), R("button", {
            key: 1,
            onClick: p[10] || (p[10] = (_) => cl("resume"))
          }, " Продолжить с ошибочного шага")) : ce("", !0),
          ["COMPLETED", "CANCELLED", "REJECTED"].includes(l.value.state) ? ce("", !0) : ($(), R("button", {
            key: 2,
            onClick: p[11] || (p[11] = (_) => cl("cancel"))
          }, " Остановить "))
        ])) : ce("", !0),
        l.value?.mode === "simulation" ? ($(), R("div", jw, [
          x("button", { onClick: Rd }, " Остановить симуляцию и удалить тестовые данные"),
          p[58] || (p[58] = x("small", null, "История и снимки шагов сохраняются.", -1))
        ])) : ce("", !0),
        x("div", {
          class: Ze(["wf-workspace", { "wf-chat-open": se.value && !l.value }]),
          inert: ae.value || void 0
        }, [
          l.value ? ce("", !0) : ($(), R("aside", qw, [
            p[60] || (p[60] = x("h3", null, "Компоненты", -1)),
            je(x("input", {
              "onUpdate:modelValue": p[12] || (p[12] = (_) => z.value = _),
              type: "search",
              placeholder: "Поиск шага"
            }, null, 512), [
              [Mt, z.value]
            ]),
            ($(!0), R(ge, null, Ve(Ne.value, (_) => ($(), R("button", {
              key: _.id,
              onClick: (W) => Cd(_)
            }, [
              x("img", {
                src: _.icon,
                alt: ""
              }, null, 8, Qw),
              x("span", eb, [
                Ae(te(_.name), 1),
                _.source_label ? ($(), R("small", tb, "Источник: " + te(_.source_label), 1)) : ce("", !0)
              ]),
              p[59] || (p[59] = x("span", null, "＋", -1))
            ], 8, Jw))), 128)),
            x("div", nb, [
              x("button", { onClick: Bd }, "Экспорт"),
              x("button", {
                onClick: p[13] || (p[13] = (_) => xe.value.click())
              }, "Импорт"),
              x("button", {
                onClick: p[14] || (p[14] = (_) => Tr("undo"))
              }, "↶"),
              x("button", {
                onClick: p[15] || (p[15] = (_) => Tr("redo"))
              }, "↷")
            ])
          ])),
          x("div", ob, [
            Pe(ue(__), {
              nodes: pd.value,
              edges: gd.value,
              "min-zoom": 0.15,
              "max-zoom": 2,
              "nodes-connectable": !l.value,
              "delete-key-code": null,
              "fit-view-on-init": "",
              onConnect: Nd,
              onNodeClick: Id,
              onNodeDragStop: Md,
              onEdgeDoubleClick: kd,
              onMoveEnd: Kt
            }, {
              "node-workflow": wt((_) => [
                Pe(cw, gl(ss(_)), null, 16)
              ]),
              "edge-workflow": wt((_) => [
                Pe(mw, gl(ss(_)), null, 16)
              ]),
              default: wt(() => [
                Pe(ue(T_), {
                  "pattern-color": "#adb7c5",
                  gap: 20
                }),
                Pe(ue(rw), { "show-interactive": !1 }),
                Pe(fw, { id: "workflow-arrow" })
              ]),
              _: 1
            }, 8, ["nodes", "edges", "nodes-connectable"])
          ]),
          x("aside", ib, [
            x("nav", null, [
              x("button", {
                onClick: p[16] || (p[16] = (_) => E.value = "parameters"),
                class: Ze({ active: E.value === "parameters" })
              }, te(l.value ? "Данные шага" : "Свойства"), 3),
              l.value ? ($(), R("button", {
                key: 0,
                onClick: p[17] || (p[17] = (_) => E.value = "history"),
                class: Ze({ active: E.value === "history" })
              }, " История", 2)) : ce("", !0),
              l.value ? ($(), R("button", {
                key: 1,
                onClick: p[18] || (p[18] = (_) => E.value = "context"),
                class: Ze({ active: E.value === "context" })
              }, " Контекст ", 2)) : ce("", !0)
            ]),
            E.value === "parameters" ? ($(), R(ge, { key: 0 }, [
              re.value ? ($(), R(ge, { key: 0 }, [
                x("h3", null, [
                  x("img", {
                    src: Ye.value[re.value.type]?.icon,
                    alt: ""
                  }, null, 8, rb),
                  Ae(te(re.value.name), 1)
                ]),
                Ye.value[re.value.type]?.source_label ? ($(), R("p", sb, " Источник: " + te(Ye.value[re.value.type].source_label), 1)) : ce("", !0),
                Ct.value ? ($(), R("p", {
                  key: 1,
                  class: Ze({ "wf-error": Ct.value.error })
                }, te(X(Ct.value.state)) + " · попыток: " + te(Ct.value.attempts) + " " + te(Ct.value.error), 3)) : ce("", !0),
                l.value ? ($(), R(ge, { key: 3 }, [
                  Ct.value?.state === "WAITING_EFFECT" ? ($(), R("section", Hb, [
                    p[90] || (p[90] = x("h3", null, "Проверьте результат во внешней системе", -1)),
                    p[91] || (p[91] = x("p", null, " Повтор возможен после подтверждения, что действие не было выполнено. ", -1)),
                    x("button", {
                      onClick: p[31] || (p[31] = (_) => dl("not_performed"))
                    }, " Действие не выполнено — повторить"),
                    x("label", null, [
                      p[89] || (p[89] = Ae("Подтверждённый выходной конверт", -1)),
                      je(x("textarea", {
                        "onUpdate:modelValue": p[32] || (p[32] = (_) => we.value = _)
                      }, null, 512), [
                        [Mt, we.value]
                      ])
                    ]),
                    x("button", {
                      onClick: p[33] || (p[33] = (_) => dl("performed"))
                    }, " Действие выполнено — сохранить результат ")
                  ])) : ce("", !0),
                  x("details", Lb, [
                    p[92] || (p[92] = x("summary", null, "Вход", -1)),
                    x("pre", null, te(Je(Cr.value.input)), 1)
                  ]),
                  x("details", Fb, [
                    p[93] || (p[93] = x("summary", null, "Выход", -1)),
                    x("pre", null, te(Je(Cr.value.output)), 1)
                  ]),
                  x("details", Ub, [
                    p[94] || (p[94] = x("summary", null, "Изменения", -1)),
                    ($(!0), R(ge, null, Ve(Cr.value.changes, (_, W) => ($(), R("div", {
                      key: W,
                      class: "wf-change"
                    }, [
                      x("code", null, te(_.path), 1),
                      x("del", null, [
                        x("pre", null, te(Je(_.before)), 1)
                      ]),
                      x("ins", null, [
                        x("pre", null, te(Je(_.after)), 1)
                      ])
                    ]))), 128))
                  ])
                ], 64)) : ($(), R(ge, { key: 2 }, [
                  x("label", null, [
                    p[61] || (p[61] = Ae("Название", -1)),
                    je(x("input", {
                      "onUpdate:modelValue": p[19] || (p[19] = (_) => re.value.name = _),
                      onChange: ht
                    }, null, 544), [
                      [Mt, re.value.name]
                    ])
                  ]),
                  x("p", lb, te(re.value.id), 1),
                  re.value.type === "core.set" ? ($(), R("p", ab, " values: поля context.* и значения. Ссылка на входное поле: =context.имя ")) : ce("", !0),
                  re.value.type === "core.condition" ? ($(), R("p", ub, " path, operator (equals, contains, exists, greater), value ")) : ce("", !0),
                  re.value.type === "core.trigger" ? ($(), R("p", cb, te(re.value.parameters.action ? "Процесс запускается кнопкой в карточке подходящего объекта." : "При появлении объекта выбранного типа связанные процессы запускаются параллельно."), 1)) : ce("", !0),
                  re.value.type === "core.review" ? ($(), R("p", db, " title и description: запрос пользователю ")) : ce("", !0),
                  re.value.type === "core.optional" ? ($(), R(ge, { key: 4 }, [
                    x("label", null, [
                      p[63] || (p[63] = Ae("Установленный компонент", -1)),
                      x("select", {
                        onChange: p[20] || (p[20] = (_) => St(_.target.value))
                      }, [
                        p[62] || (p[62] = x("option", { value: "" }, " Выберите компонент или задайте ID ниже ", -1)),
                        ($(!0), R(ge, null, Ve(i.value, (_, W) => ($(), R("option", {
                          key: W,
                          value: W
                        }, te(_.name) + " · " + te(_.package_id) + " / " + te(_.component_id), 9, fb))), 128))
                      ], 32)
                    ]),
                    p[64] || (p[64] = x("p", { class: "wf-hint" }, " Если плагин или компонент недоступен, используется выход «Пропущено», а без его подключения — «Далее». Ошибки доступного компонента обрабатываются обычным способом. ", -1))
                  ], 64)) : ce("", !0),
                  ($(!0), R(ge, null, Ve(xt.value, ([_, W]) => ($(), R("div", { key: _ }, [
                    x("label", null, [
                      Ae(te(W.title || _), 1),
                      re.value.type === "core.confluence.publish" && _ === "plugin_id" ? ($(), R("select", {
                        key: 0,
                        "aria-label": "Источник Confluence",
                        value: re.value.parameters[_] || "",
                        onChange: (ye) => Bn(_, W, ye.target.value)
                      }, [
                        x("option", pb, te($e.value.length ? "Выберите источник" : "Нет источников Confluence"), 1),
                        re.value.parameters[_] && !$e.value.some(
                          (ye) => ye.plugin_id === re.value.parameters[_]
                        ) ? ($(), R("option", {
                          key: 0,
                          value: re.value.parameters[_],
                          disabled: ""
                        }, " Источник недоступен ", 8, gb)) : ce("", !0),
                        ($(!0), R(ge, null, Ve($e.value, (ye) => ($(), R("option", {
                          key: ye.plugin_id,
                          value: ye.plugin_id
                        }, te(ye.source_label), 9, vb))), 128))
                      ], 40, hb)) : W.enum ? ($(), R("select", {
                        key: 1,
                        "aria-label": W.title || _,
                        value: re.value.parameters[_],
                        onChange: (ye) => Bn(_, W, ye.target.value)
                      }, [
                        p[65] || (p[65] = x("option", { value: "" }, "Не задано", -1)),
                        ($(!0), R(ge, null, Ve(W.enum, (ye) => ($(), R("option", {
                          key: ye,
                          value: ye
                        }, te(W.enumNames?.[ye] || ye), 9, yb))), 128))
                      ], 40, mb)) : W.type === "boolean" ? ($(), R("input", {
                        key: 2,
                        type: "checkbox",
                        checked: re.value.parameters[_],
                        onChange: (ye) => Bn(_, W, ye.target.checked)
                      }, null, 40, _b)) : W.format === "textarea" ? ($(), R("textarea", {
                        key: 3,
                        value: Sr(_, W),
                        onChange: (ye) => Bn(_, W, ye.target.value)
                      }, null, 40, wb)) : ["string", "number", "integer"].includes(W.type) ? ($(), R("input", {
                        key: 4,
                        type: W.type === "string" ? "text" : "number",
                        value: Sr(_, W),
                        onChange: (ye) => Bn(_, W, ye.target.value)
                      }, null, 40, bb)) : ($(), R("textarea", {
                        key: 5,
                        value: Sr(_, W),
                        spellcheck: "false",
                        onChange: (ye) => Bn(_, W, ye.target.value)
                      }, null, 40, xb))
                    ])
                  ]))), 128)),
                  re.value.type === "core.trigger" ? ($(), R("section", Sb, [
                    x("label", null, [
                      x("input", {
                        type: "checkbox",
                        checked: !!re.value.parameters.action,
                        onChange: p[21] || (p[21] = (_) => ft(_.target.checked))
                      }, null, 40, Eb),
                      p[66] || (p[66] = Ae("Кнопка действия на объекте", -1))
                    ]),
                    re.value.parameters.action ? ($(), R(ge, { key: 0 }, [
                      x("label", null, [
                        p[67] || (p[67] = Ae("Код действия", -1)),
                        je(x("input", {
                          "aria-label": "Код действия",
                          "onUpdate:modelValue": p[22] || (p[22] = (_) => re.value.parameters.action.id = _),
                          onChange: dt
                        }, null, 544), [
                          [Mt, re.value.parameters.action.id]
                        ])
                      ]),
                      x("label", null, [
                        p[68] || (p[68] = Ae("Текст кнопки", -1)),
                        je(x("input", {
                          "aria-label": "Текст кнопки",
                          "onUpdate:modelValue": p[23] || (p[23] = (_) => re.value.parameters.action.label = _),
                          onChange: dt
                        }, null, 544), [
                          [Mt, re.value.parameters.action.label]
                        ])
                      ]),
                      x("label", null, [
                        je(x("input", {
                          type: "checkbox",
                          "onUpdate:modelValue": p[24] || (p[24] = (_) => re.value.parameters.action.primary = _),
                          onChange: dt
                        }, null, 544), [
                          [zr, re.value.parameters.action.primary]
                        ]),
                        p[69] || (p[69] = Ae("Выделить кнопку красным", -1))
                      ]),
                      x("label", null, [
                        p[71] || (p[71] = Ae("Если проверки не пройдены", -1)),
                        x("select", {
                          "aria-label": "Если проверки не пройдены",
                          value: re.value.parameters.action.on_check_failure || "hide",
                          onChange: p[25] || (p[25] = (_) => {
                            re.value.parameters.action.on_check_failure = _.target.value, dt();
                          })
                        }, [...p[70] || (p[70] = [
                          x("option", { value: "hide" }, "Скрыть кнопку", -1),
                          x("option", { value: "disable" }, "Показать неактивной", -1)
                        ])], 40, Cb)
                      ]),
                      p[78] || (p[78] = x("h4", null, "Правила применимости кнопки", -1)),
                      p[79] || (p[79] = x("p", { class: "wf-hint" }, " Все условия должны выполниться. Они повторно проверяются при нажатии. Без условий кнопка доступна для всех объектов выбранного типа. ", -1)),
                      p[80] || (p[80] = x("p", { class: "wf-hint" }, " Поля: title — тема, creator — создатель, original.status — статус, original.* — другие данные объекта. Для создателя выберите «Это я». ", -1)),
                      ($(!0), R(ge, null, Ve(re.value.parameters.action.checks || [], (_, W) => ($(), R("div", {
                        key: W,
                        class: "wf-action-check"
                      }, [
                        x("label", null, [
                          p[72] || (p[72] = Ae("Поле", -1)),
                          je(x("input", {
                            "aria-label": "Поле условия",
                            "onUpdate:modelValue": (ye) => _.path = ye,
                            onChange: dt,
                            list: "workflow-action-fields"
                          }, null, 40, Nb), [
                            [Mt, _.path]
                          ])
                        ]),
                        x("label", null, [
                          p[73] || (p[73] = Ae("Проверка", -1)),
                          je(x("select", {
                            "aria-label": "Проверка условия",
                            "onUpdate:modelValue": (ye) => _.operator = ye,
                            onChange: dt
                          }, [
                            ($(), R(ge, null, Ve(Sn, ([ye, We]) => x("option", {
                              key: ye,
                              value: ye
                            }, te(We), 9, Tb)), 64))
                          ], 40, kb), [
                            [Nn, _.operator]
                          ])
                        ]),
                        [
                          "exists",
                          "not_exists",
                          "is_me",
                          "in",
                          "not_in"
                        ].includes(_.operator) ? ce("", !0) : ($(), R("label", Mb, [
                          p[75] || (p[75] = Ae("Тип значения", -1)),
                          x("select", {
                            "aria-label": "Тип значения условия",
                            value: typeof _.value,
                            onChange: (ye) => fd(_, ye.target.value)
                          }, [...p[74] || (p[74] = [
                            x("option", { value: "string" }, "Текст", -1),
                            x("option", { value: "number" }, "Число", -1),
                            x("option", { value: "boolean" }, " Да / нет (true / false) ", -1),
                            x("option", { value: "object" }, "JSON", -1)
                          ])], 40, Ib)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          _.operator
                        ) ? ce("", !0) : ($(), R("label", $b, [
                          p[76] || (p[76] = Ae("Значение", -1)),
                          x("input", {
                            "aria-label": "Значение условия",
                            value: ["in", "not_in"].includes(_.operator) || typeof _.value == "object" ? Je(_.value) : _.value,
                            onChange: (ye) => ni(_, ye.target.value)
                          }, null, 40, Pb)
                        ])),
                        ["exists", "not_exists", "is_me"].includes(
                          _.operator
                        ) ? ce("", !0) : ($(), R("label", Ab, [
                          je(x("input", {
                            type: "checkbox",
                            "onUpdate:modelValue": (ye) => _.ignore_case = ye,
                            onChange: dt
                          }, null, 40, Ob), [
                            [zr, _.ignore_case]
                          ]),
                          p[77] || (p[77] = Ae("Без учёта регистра", -1))
                        ])),
                        x("button", {
                          onClick: (ye) => ti(W)
                        }, " Удалить условие ", 8, Db)
                      ]))), 128)),
                      p[81] || (p[81] = Pl('<datalist id="workflow-action-fields"><option value="title"></option><option value="creator"></option><option value="original.status"></option><option value="original.priority"></option><option value="source.id"></option><option value="sender.address"></option></datalist>', 1)),
                      x("button", { onClick: Et }, "Добавить условие")
                    ], 64)) : ce("", !0)
                  ])) : ce("", !0),
                  x("label", null, [
                    p[82] || (p[82] = Ae("Параметры JSON", -1)),
                    je(x("textarea", {
                      "onUpdate:modelValue": p[26] || (p[26] = (_) => k.value = _),
                      spellcheck: "false"
                    }, null, 512), [
                      [Mt, k.value]
                    ])
                  ]),
                  x("button", { onClick: $d }, "Применить параметры"),
                  x("details", null, [
                    p[88] || (p[88] = x("summary", null, "Выполнение и ошибки", -1)),
                    x("label", null, [
                      p[83] || (p[83] = Ae("Число попыток", -1)),
                      x("input", {
                        type: "number",
                        min: "1",
                        max: "8",
                        value: re.value.settings?.max_attempts || re.value.parameters?.max_attempts || 3,
                        onChange: p[27] || (p[27] = (_) => oi("max_attempts", Number(_.target.value)))
                      }, null, 40, Rb)
                    ]),
                    x("label", null, [
                      p[85] || (p[85] = Ae("После ошибки", -1)),
                      x("select", {
                        value: re.value.settings?.on_error || re.value.parameters?.on_error || "stop",
                        onChange: p[28] || (p[28] = (_) => oi("on_error", _.target.value))
                      }, [...p[84] || (p[84] = [
                        x("option", { value: "stop" }, "Остановить процесс", -1),
                        x("option", { value: "branch" }, "Перейти по ветке ошибки", -1),
                        x("option", { value: "continue" }, " Продолжить (необязательный шаг) ", -1)
                      ])], 40, Vb)
                    ]),
                    x("label", null, [
                      x("input", {
                        type: "checkbox",
                        checked: re.value.settings?.optional,
                        onChange: p[29] || (p[29] = (_) => oi("optional", _.target.checked))
                      }, null, 40, Bb),
                      p[86] || (p[86] = Ae("Необязательный шаг", -1))
                    ]),
                    x("label", null, [
                      x("input", {
                        type: "checkbox",
                        checked: re.value.settings?.require_review,
                        onChange: p[30] || (p[30] = (_) => oi("require_review", _.target.checked))
                      }, null, 40, zb),
                      p[87] || (p[87] = Ae("Подтверждение внешнего действия", -1))
                    ])
                  ]),
                  x("button", { onClick: Od }, "Проверить этот шаг"),
                  x("div", { class: "wf-node-actions" }, [
                    x("button", { onClick: Td }, "Дублировать"),
                    x("button", { onClick: al }, "Удалить шаг")
                  ])
                ], 64))
              ], 64)) : ($(), R("p", Gb, "Выберите шаг на схеме"))
            ], 64)) : E.value === "history" ? ($(), R(ge, { key: 1 }, [
              p[95] || (p[95] = x("h3", null, "История движения", -1)),
              ($(!0), R(ge, null, Ve(l.value.history, (_, W) => ($(), R("button", {
                key: _.id,
                class: Ze(["wf-history-item", { active: Y.value === W }]),
                onClick: (ye) => {
                  Y.value = W, a.value = _.node_id, E.value = "parameters";
                }
              }, [
                x("time", null, te(new Date(_.created_at).toLocaleTimeString()), 1),
                x("strong", null, te(s.value.nodes.find((ye) => ye.id === _.node_id)?.name || _.kind), 1),
                x("span", null, te(_.kind === "transition" ? `${Er(_.data.from)} → ${Er(_.data.to)}` : X(_.kind.toUpperCase())), 1),
                _.data.changes?.length ? ($(), R("small", Wb, "Изменений: " + te(_.data.changes.length), 1)) : ce("", !0)
              ], 10, Yb))), 128)),
              l.value.children.length ? ($(), R("h3", Kb, "Дочерние процессы")) : ce("", !0),
              ($(!0), R(ge, null, Ve(l.value.children, (_) => ($(), R("button", {
                key: _.id,
                onClick: (W) => Xt(_.definition_id, _.id)
              }, te(_.object_type) + " · " + te(X(_.state)), 9, Xb))), 128))
            ], 64)) : ($(), R(ge, { key: 2 }, [
              p[96] || (p[96] = x("h3", null, "Текущий контекст", -1)),
              x("pre", null, te(Je(l.value.output.context)), 1),
              p[97] || (p[97] = x("h3", null, "История изменений контекста", -1)),
              ($(!0), R(ge, null, Ve(l.value.history, (_) => ($(), R(ge, {
                key: _.id
              }, [
                _.data.changes?.some((W) => W.path.startsWith("/context")) ? ($(), R("div", jb, [
                  x("strong", null, te(Er(_.node_id)) + " · " + te(new Date(_.created_at).toLocaleTimeString()), 1),
                  ($(!0), R(ge, null, Ve(_.data.changes.filter(
                    (W) => W.path.startsWith("/context")
                  ), (W, ye) => ($(), R("div", {
                    key: ye,
                    class: "wf-change"
                  }, [
                    x("code", null, te(W.path), 1),
                    x("del", null, [
                      x("pre", null, te(Je(W.before)), 1)
                    ]),
                    x("ins", null, [
                      x("pre", null, te(Je(W.after)), 1)
                    ])
                  ]))), 128))
                ])) : ce("", !0)
              ], 64))), 128))
            ], 64))
          ]),
          se.value && !l.value ? ($(), R("section", Zb, [
            x("div", qb, [
              p[98] || (p[98] = x("strong", null, "Чат с редактором процессов", -1)),
              x("button", {
                onClick: sl,
                disabled: c.value || A.value
              }, " Новый диалог", 8, Jb),
              x("button", {
                onClick: p[34] || (p[34] = (_) => ri()),
                disabled: ae.value,
                "aria-label": "Закрыть чат"
              }, " × ", 8, Qb)
            ]),
            x("div", {
              ref_key: "promptLog",
              ref: G,
              class: "wf-prompt-log",
              role: "log",
              "aria-label": "Диалог с LLM",
              "aria-live": "polite",
              onScroll: p[35] || (p[35] = (_) => H.value = _.target.scrollHeight - _.target.scrollTop - _.target.clientHeight < 48)
            }, [
              M.value.length ? ce("", !0) : ($(), R("p", e1, " Опишите изменения. На уточняющие вопросы можно отвечать отдельными сообщениями. Доступные источники редактор найдёт сам. ")),
              ($(!0), R(ge, null, Ve(M.value, (_, W) => ($(), R("article", {
                key: W,
                class: Ze(["wf-prompt-message", [_.role, _.state]])
              }, [
                x("strong", null, te(_.role === "user" ? "Вы" : "Редактор"), 1),
                x("p", null, te(_.content || "Готовлю ответ…"), 1)
              ], 2))), 128)),
              j.value ? ($(), R("div", t1, [
                j.value.graph ? ($(), R("details", n1, [
                  p[99] || (p[99] = x("summary", null, "Изменения графа", -1)),
                  x("pre", null, te(JSON.stringify(j.value.changes, null, 2)), 1)
                ])) : ce("", !0)
              ])) : ce("", !0)
            ], 544),
            A.value ? ($(), R("p", o1, [
              Ae(te(L.value), 1),
              O.value ? ($(), R("span", i1, " · Получено " + te(O.value.toLocaleString()) + " символов", 1)) : ce("", !0)
            ])) : ce("", !0),
            p[100] || (p[100] = x("label", { for: "wf-llm-prompt" }, "Сообщение редактору", -1)),
            x("div", r1, [
              je(x("textarea", {
                id: "wf-llm-prompt",
                "onUpdate:modelValue": p[36] || (p[36] = (_) => ee.value = _),
                rows: "2",
                maxlength: "8000",
                disabled: A.value,
                placeholder: "Опишите изменение или ответьте на вопрос",
                onKeydown: [
                  Zl(Hr(kr, ["ctrl", "prevent"]), ["enter"]),
                  Zl(Hr(kr, ["meta", "prevent"]), ["enter"])
                ]
              }, null, 40, s1), [
                [Mt, ee.value]
              ]),
              x("button", {
                class: "primary",
                onClick: kr,
                disabled: c.value || A.value || !ee.value.trim()
              }, " Отправить ", 8, l1)
            ]),
            A.value && !ae.value ? ($(), R("button", {
              key: 1,
              onClick: ii
            }, " Отменить запрос ")) : ce("", !0),
            p[101] || (p[101] = x("small", { class: "wf-prompt-hint" }, "Ctrl/⌘+Enter — отправить. Проверенные изменения сохраняются автоматически.", -1))
          ])) : ce("", !0)
        ], 10, Zw)
      ], 64)) : ($(), R(ge, { key: 1 }, [
        x("header", ww, [
          p[48] || (p[48] = x("div", null, [
            x("h2", null, "Процессы"),
            x("p", null, "Процессы обработки событий и действий на объектах")
          ], -1)),
          x("div", bw, [
            x("button", {
              onClick: p[1] || (p[1] = (_) => xe.value.click())
            }, "Импортировать процесс"),
            x("button", {
              class: "primary",
              onClick: Sd
            }, "Создать процесс")
          ])
        ]),
        x("div", xw, [
          ($(!0), R(ge, null, Ve(n.value, (_) => ($(), R("button", {
            key: _.id,
            class: "wf-list-item",
            onClick: (W) => Xt(_.id)
          }, [
            x("span", null, [
              x("strong", null, te(_.name), 1),
              x("small", null, te(_.description), 1)
            ]),
            x("span", null, [
              Ae(te(_.enabled ? "Включён" : "Отключён") + " · " + te(_.published_version ? `Версия ${_.published_version}` : "Черновик"), 1),
              x("small", null, te(_.active_runs) + " активных запусков", 1),
              _.pending_update ? ($(), R("small", Ew, "Обновление требует слияния")) : ce("", !0)
            ]),
            p[49] || (p[49] = x("span", null, "→", -1))
          ], 8, Sw))), 128))
        ])
      ], 64)),
      Se.value ? ($(), R("div", a1, [
        x("section", u1, [
          x("header", null, [
            p[102] || (p[102] = x("h2", null, "Импорт процесса", -1)),
            x("button", {
              onClick: p[37] || (p[37] = (_) => {
                Se.value = null, oe.value = null;
              })
            }, " × ")
          ]),
          p[105] || (p[105] = x("p", null, " Импорт создаст новый отключённый черновик. Проверьте код JavaScript и выберите локальные источники. ", -1)),
          oe.value ? ($(), R(ge, { key: 0 }, [
            ($(!0), R(ge, null, Ve(oe.value.issues, (_) => ($(), R("p", {
              key: _,
              class: "wf-error"
            }, te(_), 1))), 128)),
            ($(!0), R(ge, null, Ve(oe.value.optional_components || [], (_) => ($(), R("p", {
              key: _.node_id,
              class: "wf-hint"
            }, " Опционально: " + te(_.package_id) + " / " + te(_.component_id) + " — " + te(_.available ? "доступен" : "будет пропущен") + " " + te(_.error || ""), 1))), 128)),
            ($(!0), R(ge, null, Ve(oe.value.plugins, (_) => ($(), R("label", {
              key: _.dependency.id
            }, [
              Ae(te(_.dependency.package_id) + " / " + te(_.dependency.component_id) + " · версия " + te(_.dependency.component_version), 1),
              je(x("select", {
                "onUpdate:modelValue": (W) => ie.value.plugins[_.dependency.id] = W,
                onChange: Mr
              }, [
                p[103] || (p[103] = x("option", { value: "" }, "Выберите установленный компонент", -1)),
                ($(!0), R(ge, null, Ve(_.candidates, (W) => ($(), R("option", {
                  key: W.id,
                  value: W.id
                }, te(W.label), 9, d1))), 128))
              ], 40, c1), [
                [Nn, ie.value.plugins[_.dependency.id]]
              ])
            ]))), 128)),
            ($(!0), R(ge, null, Ve(oe.value.bindings, (_) => ($(), R("label", {
              key: _.binding.id
            }, [
              Ae(te(_.binding.id) + " · " + te(_.binding.source_type || _.binding.package_id), 1),
              je(x("select", {
                "onUpdate:modelValue": (W) => ie.value.bindings[_.binding.id] = W,
                onChange: Mr
              }, [
                p[104] || (p[104] = x("option", { value: "" }, "Выберите локальный источник", -1)),
                ($(!0), R(ge, null, Ve(_.candidates, (W) => ($(), R("option", {
                  key: W.id,
                  value: W.id
                }, te(W.label), 9, h1))), 128))
              ], 40, f1), [
                [Nn, ie.value.bindings[_.binding.id]]
              ])
            ]))), 128)),
            oe.value.ready ? ($(), R("p", p1, " Проверка пройдена. Секреты, история и активные запуски не переносятся. ")) : ce("", !0)
          ], 64)) : ce("", !0),
          x("footer", null, [
            x("button", {
              onClick: p[38] || (p[38] = (_) => {
                Se.value = null, oe.value = null;
              })
            }, " Отмена"),
            x("button", {
              class: "primary",
              disabled: !oe.value?.ready || c.value,
              onClick: Hd
            }, " Импортировать черновик ", 8, g1)
          ])
        ])
      ])) : ce("", !0),
      he.value ? ($(), R("div", v1, [
        x("section", m1, [
          x("header", null, [
            p[106] || (p[106] = x("h2", null, "Проверка шага", -1)),
            x("button", {
              onClick: p[39] || (p[39] = (_) => he.value = !1)
            }, "×")
          ]),
          p[107] || (p[107] = x("p", null, " Входной конверт JSON. Изменения выполняются в отдельной области симуляции. ", -1)),
          je(x("textarea", {
            "onUpdate:modelValue": p[40] || (p[40] = (_) => Ce.value = _),
            spellcheck: "false",
            style: { "min-height": "350px" }
          }, null, 512), [
            [Mt, Ce.value]
          ]),
          x("footer", null, [
            x("button", {
              onClick: p[41] || (p[41] = (_) => he.value = !1)
            }, "Отмена"),
            x("button", {
              class: "primary",
              onClick: Dd
            }, "Проверить")
          ])
        ])
      ])) : ce("", !0),
      N.value ? ($(), R("div", {
        key: 5,
        class: "wf-modal-backdrop",
        onClick: p[47] || (p[47] = Hr((_) => N.value = !1, ["self"]))
      }, [
        x("section", y1, [
          x("header", null, [
            p[108] || (p[108] = x("h2", null, "Вход симуляции", -1)),
            x("button", {
              onClick: p[42] || (p[42] = (_) => N.value = !1)
            }, "×")
          ]),
          p[111] || (p[111] = x("p", null, " Выберите объект. Симуляция получит его снимок в отдельной области данных. ", -1)),
          x("label", null, [
            p[109] || (p[109] = Ae("Стартовый узел", -1)),
            je(x("select", {
              "onUpdate:modelValue": p[43] || (p[43] = (_) => P.value = _)
            }, [
              ($(!0), R(ge, null, Ve(tl.value, (_) => ($(), R("option", {
                key: _.id,
                value: _.id
              }, te(_.name), 9, _1))), 128))
            ], 512), [
              [Nn, P.value]
            ])
          ]),
          x("div", w1, [
            je(x("select", {
              "onUpdate:modelValue": p[44] || (p[44] = (_) => m.value = _),
              "aria-label": "Вид объекта"
            }, [...p[110] || (p[110] = [
              Pl('<option value="">Все объекты</option><option value="email">Письма</option><option value="message">Сообщения</option><option value="result">Результаты встреч</option><option value="merge_request">MR</option><option value="meeting">Встречи</option><option value="task">Задачи</option><option value="assignment">Поручения</option><option value="document">Документы</option><option value="thread">Переписки</option>', 10)
            ])], 512), [
              [Nn, m.value]
            ]),
            je(x("input", {
              "onUpdate:modelValue": p[45] || (p[45] = (_) => v.value = _),
              type: "search",
              placeholder: "Найти по теме или названию",
              autofocus: ""
            }, null, 512), [
              [Mt, v.value]
            ])
          ]),
          q.value ? ($(), R("p", b1, "Поиск…")) : ce("", !0),
          x("div", x1, [
            ($(!0), R(ge, null, Ve(T.value, (_) => ($(), R("button", {
              key: `${_.object_type}:${_.id}`,
              class: Ze({
                active: I.value?.id === _.id && I.value?.object_type === _.object_type
              }),
              onClick: (W) => I.value = _
            }, [
              x("strong", null, te(_.title || "Без темы"), 1),
              x("small", null, te(_.subtype) + " · " + te(new Date(_.date).toLocaleString()), 1)
            ], 10, S1))), 128)),
            !T.value.length && !q.value ? ($(), R("p", E1, "Подходящих объектов нет")) : ce("", !0)
          ]),
          x("footer", null, [
            x("button", {
              onClick: p[46] || (p[46] = (_) => N.value = !1)
            }, "Отмена"),
            x("button", {
              class: "primary",
              disabled: !I.value || c.value,
              onClick: Ad
            }, " Запустить симуляцию ", 8, C1)
          ])
        ])
      ])) : ce("", !0)
    ], 2));
  }
}, Ga = document.getElementById("workflow-editor");
Ga && lp(N1).mount(Ga);
