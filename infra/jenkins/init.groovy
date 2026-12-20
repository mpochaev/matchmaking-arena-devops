// Выполняется при каждом старте Jenkins: пользователь, задание и автоматическая пересборка
import hudson.plugins.filesystem_scm.FSSCM
import hudson.security.FullControlOnceLoggedInAuthorizationStrategy
import hudson.security.HudsonPrivateSecurityRealm
import jenkins.model.Jenkins
import jenkins.model.JenkinsLocationConfiguration
import org.jenkinsci.plugins.workflow.cps.CpsScmFlowDefinition
import org.jenkinsci.plugins.workflow.job.WorkflowJob

def jenkins = Jenkins.get()

// Вход: admin / admin
def realm = new HudsonPrivateSecurityRealm(false)
realm.createAccount('admin', 'admin')
jenkins.securityRealm = realm
def strategy = new FullControlOnceLoggedInAuthorizationStrategy()
strategy.allowAnonymousRead = false
jenkins.authorizationStrategy = strategy
jenkins.numExecutors = 1
jenkins.noUsageStatistics = true
JenkinsLocationConfiguration.get().url = "http://localhost:${System.getenv('JENKINS_PORT') ?: '8090'}/"

// Предупреждения для администратора, которые не относятся к учебному стенду
jenkins.administrativeMonitors.each { if (it.activated) it.disable(true) }

// Задание: Jenkinsfile и код берутся из папки проекта /project
def job = jenkins.getItem('matchmaking-arena') ?: jenkins.createProject(WorkflowJob, 'matchmaking-arena')
job.description = 'Сборка и запуск Matchmaking Arena из папки проекта'
def definition = new CpsScmFlowDefinition(new FSSCM('/project', true, true, false, null), 'Jenkinsfile')
definition.lightweight = false
job.definition = definition
job.save()
jenkins.save()

// При каждом (пере)запуске Jenkins проект пересобирается сам, без веб-хуков
job.scheduleBuild2(5)
