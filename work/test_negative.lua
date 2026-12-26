-- A Negative edition carries one slot. Exercise the shop endpoint itself.
SMODS={load_file=function(file)return loadfile("automods/balatrobot/"..file)end}
BB_ERROR_NAMES={BAD_REQUEST="BAD_REQUEST",NOT_ALLOWED="NOT_ALLOWED"}
love={timer={getTime=function() return 0 end}}
Event=function(e)return e end
sendDebugMessage=function()end
G={STATES={SHOP=1}}
local buy=dofile("automods/balatrobot/src/lua/endpoints/buy.lua").execute
local function check(edition,count,limit,dollars,allowed,kind)
  local used,answer,wait=0,nil,nil
  local button={}
  kind=kind or "JOKER"
  local card={name="test",set=kind,cost={buy=9},modifier=edition and {edition=edition} or nil}
  local v={money=dollars,shop={count=1,cards={card}},jokers={count=4,limit=5},consumables={count=0,limit=2}}
  local dest=kind=="JOKER" and v.jokers or v.consumables
  dest.count=count;dest.limit=limit
  G={STATE=1,STATES={SHOP=1},GAME={dollars=dollars,bankrupt_at=0},E_MANAGER={add_event=function(_,e)wait=e.func end},
     jokers={config={card_count=v.jokers.count}},consumeables={config={card_count=v.consumables.count}},
     shop_jokers={config={card_count=1},cards={{children={buy_button={definition=button}}}}},FUNCS={}}
  BB_GAMESTATE={get_gamestate=function()return v end}
  G.FUNCS.buy_from_shop=function(btn)assert(btn==button);used=used+1 end
  -- No client-supplied request attribute may create a slot.
  buy({card=0,edition="NEGATIVE"},function(x)assert(answer==nil);answer=x end)
  if not allowed then
    assert(used==0 and not wait and answer.name=="BAD_REQUEST")
    return
  end
  assert(used==1 and wait and not answer)
  assert(not wait() and not answer)
  local real=kind=="JOKER" and G.jokers or G.consumeables
  real.config.card_count=count+1
  G.shop_jokers.config.card_count=0
  assert(not wait() and not answer)
  G.GAME.dollars=dollars-9
  assert(wait() and answer==v and used==1)
end
check("NEGATIVE",5,5,42,true)
check("NEGATIVE",6,5,42,false)
check("NEGATIVE",5,5,8,false)
check("NEGATIVE",1,1,9,true)
check("FOIL",5,5,42,false)
check(nil,5,5,42,false)
check(nil,4,5,42,true)
check("NEGATIVE",2,2,9,true,"PLANET")
check("HOLO",2,2,9,false,"PLANET")
print("PASS Negative carries one shop slot, prices and full regular slots enforced, no request override")
