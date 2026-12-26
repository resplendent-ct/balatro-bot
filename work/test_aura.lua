-- A stored Aura has no max_highlighted in game data. Do not bypass the
-- game's own can_use_consumeable check, even with a correctly sized target.
SMODS={load_file=function(file) return loadfile("automods/balatrobot/"..file) end}
BB_ERROR_NAMES={BAD_REQUEST="BAD_REQUEST",NOT_ALLOWED="NOT_ALLOWED",INVALID_STATE="INVALID_STATE"}
sendDebugMessage=function()end
Event=function(e) return e end
local answer, completion, checks, uses
local function callback(v) assert(answer==nil); answer=v end
local function setup(key,cfg)
  answer=nil; completion=nil; checks=0; uses=0
  local cons={ability={name=key,consumeable=cfg},config={center={key=key}}}
  G={STATE=1,STATES={SELECTING_HAND=1,SHOP=2},GAME={},CONTROLLER={locks={}},
    consumeables={cards={cons}},hand={cards={{},{},{edition={foil=true}}},highlighted={}},
    E_MANAGER={add_event=function(_,e)completion=e.func end},
    FUNCS={use_card=function(ui)assert(ui.config.ref_table==cons);uses=uses+1 end}}
  function G.hand:remove_from_highlighted(card)
    for i,x in ipairs(self.highlighted) do if x==card then table.remove(self.highlighted,i);return end end
  end
  function G.hand:add_to_highlighted(card) table.insert(self.highlighted,card) end
  function cons:can_use_consumeable()
    checks=checks+1
    if key~="c_aura" then return true end
    return #G.hand.highlighted==1 and not G.hand.highlighted[1].edition
  end
  function cons:check_use()return false end
  BB_GAMESTATE={get_gamestate=function()return {state=G.STATE}end}
end
setup("c_aura",{})
local use=dofile("automods/balatrobot/src/lua/endpoints/use.lua").execute
for _,targets in ipairs({{}, {0,1}, {3}, {-1}}) do
  setup("c_aura",{})
  use({consumable=0,cards=targets},callback)
  assert(answer.name=="BAD_REQUEST" and uses==0 and checks==0 and completion==nil)
end
setup("c_aura",{})
G.STATE=2
use({consumable=0,cards={0}},callback)
assert(answer.name=="INVALID_STATE" and uses==0)
setup("c_aura",{})
use({consumable=0,cards={2}},callback)
assert(answer.name=="NOT_ALLOWED" and checks==1 and uses==0)
local cfg={}
setup("c_aura",cfg)
G.hand.highlighted={G.hand.cards[1]}
use({consumable=0,cards={1}},callback)
assert(checks==1 and uses==1 and not answer and G.hand.highlighted[1]==G.hand.cards[2])
assert(cfg.max_highlighted==nil)
G.GAME.STOP_USE=1
assert(not completion() and not answer)
G.GAME.STOP_USE=0
assert(completion() and answer.state==1)
setup("c_death",{min_highlighted=2,max_highlighted=2})
use({consumable=0,cards={0}},callback)
assert(answer.name=="BAD_REQUEST" and uses==0)
setup("c_death",{min_highlighted=2,max_highlighted=2})
use({consumable=0,cards={0,1}},callback)
assert(uses==1 and #G.hand.highlighted==2 and completion() and answer.state==1)
setup("c_hermit",{})
G.STATE=2
use({consumable=0},callback)
assert(uses==1 and completion() and answer.state==2)
print("PASS stored Aura selects exactly one legal card, checks game rules, preserves Death and unselected cards")
