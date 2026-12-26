-- Only available in the separate automatic profile. No seed, arbitrary load,
-- arbitrary restart, save editing or unrestricted start/menu actions.
local keep_small,keep_big,known = {tag_coupon=true,tag_foil=true,tag_holo=true,tag_investment=true},{tag_investment=true},{tag_boss=true,tag_charm=true,tag_coupon=true,tag_d_six=true,tag_double=true,tag_economy=true,tag_foil=true,tag_holo=true,tag_investment=true,tag_juggle=true,tag_polychrome=true,tag_rare=true,tag_skip=true,tag_uncommon=true,tag_voucher=true}
local limit = 3
local token = os.getenv('BALATROBOT_AUTO_KEY')
local function isolated()
  return token and #token>=24 and love.filesystem.getIdentity()=='BalatroBot-Auto'
     and love.filesystem.getSaveDirectory():match('/BalatroBot%-Auto$') ~= nil
end
local pending, opening, offered, serial = nil,nil,nil,0
local function timestamp() return love.timer.getTime() end
local function back(g)
  return g and g.selected_back and g.selected_back.effect and g.selected_back.effect.center and g.selected_back.effect.center.key
end
local function auto_deck()
  local b=G.P_CENTERS or {}
  if b.b_checkered and b.b_checkered.unlocked then return 'CHECKERED',b.b_checkered end
  if b.b_red and b.b_red.unlocked then return 'RED',b.b_red end
end

-- Positively identify the newly created game. A continued game or manual
-- start, even with an identical deck, cannot inherit a retry permission.
local start_game=G.start_run
G.start_run=function(self,args,...)
  local request=pending
  pending,opening,offered=nil,nil,nil
  local result=start_game(self,args,...)
  if request and request.args and request.args==args and not (args.savetext or args.seed or args.challenge)
     and back(self.GAME)==request.key and self.GAME.stake==1 then
    opening={game=self.GAME,key=request.key,retries=request.retries,expires=timestamp()+20}
  end
  return result
end

local function eligible()
  local g,ctrl=G.GAME,G.CONTROLLER
  if not opening or opening.game~=g or G.STATE~=G.STATES.BLIND_SELECT
     or G.STAGE~=G.STAGES.RUN or not G.STATE_COMPLETE or not G.blind_select_opts
     or g.stake~=1 or back(g)~=opening.key or g.won or g.seeded or g.challenge
     or g.round~=0 or g.blind_on_deck~='Small' or (g.skips or 0)~=0 or (g.tags and #g.tags>0)
     or g.last_tarot_planet or timestamp()>opening.expires then return end
  local r=g.round_resets or {}
  local states=r.blind_states or {}
  if r.ante~=1 or r.boss_rerolled or states.Small~='Select' or states.Big~='Upcoming' then return end
  for _,n in pairs(g.consumeable_usage_total or {}) do
    if type(n)=='number' and n>0 then return end
  end
  local t=r.blind_tags or {}
  if not t.Small or not t.Big or not ctrl or G.SETTINGS.paused or G.OVERLAY_MENU or ctrl.locked
     or (ctrl.locks or {}).frame or ctrl.frame_buttonpress or not ctrl.held_key_times
     or ctrl.held_key_times.r or (ctrl.held_keys or {}).r then return end
  return t.Small,t.Big
end

local function current()
  if not isolated() or not G or not G.SETTINGS or not G.GAME then return end
  if pending then
    if pending.op=='menu' and G.STATE==G.STATES.MENU then pending=nil end
  end
  if pending then
    if timestamp() < pending.until_time then return end
    -- The request was consumed, but no transition was observed. Never
    -- authorize a second retry against the same physical opening.
    pending=nil
  end
  if G.STATE==G.STATES.GAME_OVER and G.STATE_COMPLETE and G.OVERLAY_MENU
     and G.OVERLAY_MENU.get_UIE_by_ID and G.OVERLAY_MENU:get_UIE_by_ID('from_game_over') then
    return {op='menu'}
  end
  if G.STATE==G.STATES.MENU and G.MAIN_MENU_UI and not G.OVERLAY_MENU and not G.SETTINGS.paused then
    if love.filesystem.getInfo(G.SETTINGS.profile..'/save.jkr') then
      local ok,can=pcall(G.FUNCS.can_continue,{config={func=true}})
      if ok and can and G.SAVED_GAME and G.SAVED_GAME.GAME then return {op='resume'} end
      return {op='invalid_save'}
    end
    local deck=auto_deck()
    if deck then return {op='new',deck=deck,stake='WHITE'} end
  end
  local small,big=eligible()
  if small then return {op='retry',small=small,big=big,retries=opening.retries} end
end
local function same(a,b)
  return a and b and a.op==b.op and a.deck==b.deck and a.small==b.small and a.big==b.big
     and a.retries==b.retries
end
local get=BB_GAMESTATE.get_gamestate
BB_GAMESTATE.get_gamestate=function(...)
  local gs=get(...)
  local now=current()
  if now then
    if not offered or offered.game~=G.GAME or not same(now,offered.data) then
      serial=serial+1
      offered={game=G.GAME,data=now,ticket='auto-'..tostring(serial)}
    end
    now.ticket=offered.ticket
    gs.bot_stats=gs.bot_stats or {}
    if now.op=='retry' then gs.bot_stats.opening=now else gs.bot_stats.auto=now end
  else
    offered=nil
  end
  return gs
end
local function perform(info)
  local op=info.op
  if op=='new' then
    local deck,center=auto_deck()
    if not deck or info.deck~=deck then return false end
    G.FUNCS.setup_run({config={}})
    G.FUNCS.exit_overlay_menu()
    G.GAME.selected_back:change_to(center)
    if G.GAME.viewed_back then G.GAME.viewed_back:change_to(center) end
    local args={stake=1}
    pending.key,pending.retries,pending.args=center.key,0,args
    G.FUNCS.start_run(nil,args)
  elseif op=='resume' then
    G.FUNCS.start_run(nil,{savetext=G.SAVED_GAME})
  elseif op=='menu' then
    G.FUNCS.go_to_menu({})
  elseif op=='retry' then
    if not known[info.small] or not known[info.big] or keep_small[info.small]
       or keep_big[info.big] or info.retries>=limit then return false end
    local c=G.CONTROLLER
    pending.key,pending.retries=opening.key,info.retries+1
    opening=nil
    -- Use the game's existing quick restart. Capture the exact new run
    -- arguments and restore the callback even on errors. No OS-level input.
    local orig=G.FUNCS.start_run
    G.FUNCS.start_run=function(e,args,...)
      pending.args=args
      return orig(e,args,...)
    end
    c.held_key_times.r=1
    local ok=pcall(c.key_hold_update,c,'r',0)
    G.FUNCS.start_run=orig
    local accepted=ok and c.held_key_times.r==nil and (not pending or pending.args~=nil)
    c.held_key_times.r=nil
    return accepted
  else return false end
  return true
end
return {
  name='auto_advance',
  description='Use a current invitation from the isolated automatic game',
  schema={
    ticket={type='string',required=true,description='One-time state ticket'},
    op={type='string',required=true,description='Invited transition'},
    token={type='string',required=true,description='Local launcher credential'}
  },
  requires_state={G.STATES.MENU,G.STATES.GAME_OVER,G.STATES.BLIND_SELECT},
  execute=function(args,reply)
    if not isolated() or not args or args.token~=token or not offered or args.ticket~=offered.ticket
       or offered.game~=G.GAME or args.op~=offered.data.op then reply({accepted=false}); return end
    local now=current()
    if not same(now,offered.data) then reply({accepted=false}); return end
    pending={op=now.op,until_time=timestamp()+8}
    offered=nil
    local ok,accepted=pcall(perform,now)
    if not ok or not accepted then pending=nil end
    reply({accepted=ok and accepted==true})
  end
}
